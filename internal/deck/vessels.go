package deck

import (
	"cmp"
	"hash/fnv"
	"strings"
	"time"

	"github.com/havluma/carrier/msg"
	"github.com/havluma/maren/internal/caller"
)

// The voices of vessels come into the stream as blocks of their own (the
// vessel's colour), said by the carrier's msg: what the harbor's own folder
// and the vessels it knows (Wick) say in their voice.log, pushed line by line
// as it is written (Config.Follow).

// voiceBlock is a message of a vessel as a block of its own: the sender's
// name (and the one it is said to, when it says so) and the time on its
// first line, then what kind of message it is and what it is about (bold),
// then the text whole. The harbor's own voice has the harbor's colour; any
// other sender (a crew vessel, Wick) a colour of its own, from its name. label: the captain's
// line its re: belongs to (Model.label), its cause before by:.
func voiceBlock(r renderer, who string, v msg.Voice, vessel string, now time.Time, label string) []string {
	sp := spVessel
	if isHarbor(vessel) || strings.EqualFold(v.From, "harbor") {
		sp = spHarbor
	}
	if caller.IsPerson(v.From) { // the person's words in the harbor's voice: as typed
		return liveWords(r, who, v.Time, now, v.Text)
	}
	if sp == spHarbor && caller.IsPerson(v.To) { // an answer to him (re: or not): no band (amber = needs you only)
		return liveReply(r, who, collective(v.From, vessel), v.Time, now, v.Text)
	}
	name := collective(v.From, vessel)
	if v.To != "" {
		name += " " + msg.Arrow + " " + collective(v.To, vessel)
	}
	// its cause apart: "↳ <cause>"
	about, _, _ := strings.Cut(v.About, " · by: ")
	cause := cmp.Or(label, byOf(v.About))
	if sp == spVessel && v.Kind == msg.Made && strings.HasPrefix(v.About, "turn") && v.To == "" { // a turn's made: its text, no label
		return liveTalk(r, firstNonEmpty(v.From, vessel), name, caused("report", cause), v.Time, now, v.Text)
	}
	head := string(v.Kind)
	if about != "" {
		head += " · " + about
	}
	head = caused(head, cause)
	if (v.Kind == msg.Need || v.Kind == msg.Ask) && (v.To == "" || caller.IsPerson(v.To)) { // for the captain: the accent, marked ?
		return liveQuestion(r, name, head, v.Time, now, v.Text)
	}
	return liveTalk(r, collective(firstNonEmpty(v.From, vessel), vessel), name, head, v.Time, now, v.Text) // talk: plain, under a quiet head
}

// wordsKey is whose words a block has: a vessel's (or a sibling's in its voice: from), one of
// its turns (msg.Words's About).
type wordsKey struct{ vessel, from, about string }

// printWords puts a piece of a vessel's words (a words line of its voice, as the model wrote
// it) in the stream: its whole lines as more of the turn's open block, or as a new one, dim
// and headed "draft". They stay: the answer or made of the turn is a block of its own.
func (m *Model) printWords(x Voice) {
	v := x.Line
	k := wordsKey{x.Vessel, v.From, v.About}
	text := m.words[k] + v.Text
	i := strings.LastIndexByte(text, '\n')
	if i < 0 {
		m.words[k] = text
		return
	}
	if m.words[k] = text[i+1:]; m.words[k] == "" {
		delete(m.words, k)
	}
	if emptyDraft(text[:i]) || m.lastN == m.printed && strings.TrimSpace(text[:i]) == strings.TrimSpace(m.lastText) { // a repeat of the block above: folded

		return
	}
	who, name := spVessel, firstNonEmpty(v.From, x.Vessel)
	if isHarbor(x.Vessel) || strings.EqualFold(v.From, "harbor") {
		who, name = spHarbor, collective(name, x.shown())
	}
	if reOf(v.About) != "" && isHarbor(x.Vessel) { // a harbor's turn for the captain's words
		name += " " + msg.Arrow + " " + m.person()
	}
	more := m.open == who && m.wordsAt == k && m.wordsN == m.printed
	now := m.now()
	starter := cmp.Or(m.label(v.About), byOf(v.About))
	c := func(r renderer) []string { return liveDraft(r, name, starter, v.Time, now, text[:i], more) }
	m.printKind(c, kDraft)
	m.open, m.wordsAt, m.wordsN = who, k, m.printed
	m.lastText, m.lastN = text[:i], m.printed
	if !more || m.draft.vessel != x.Vessel {
		m.draft.text = ""
	}
	m.draft.vessel, m.draft.text, m.draft.n = x.Vessel, m.draft.text+text[:i]+"\n", m.printed
}

// sameAsDraft: x is a vessel's turn report (made) with word for word the text of the draft block
// just above it (append-only, the draft stays): the report shows its head only.
func (m *Model) sameAsDraft(x Voice) bool {
	v := x.Line
	return v.Kind == msg.Made && strings.HasPrefix(v.About, "turn") && v.To == "" && !isHarbor(x.Vessel) && m.draft.n == m.printed &&
		m.draft.vessel == x.Vessel && strings.TrimSpace(m.draft.text) == strings.TrimSpace(v.Text) && v.Text != ""
}

// emptyDraft: words with nothing for the captain, the vessel's protocol (the vessel runner's): the
// whole text "quiet", or the ears' closing line "ears: useful …; noise …; missed …".
func emptyDraft(text string) bool {
	t := strings.TrimSpace(text)
	return t == "quiet" || strings.HasPrefix(t, "ears:")
}

// fromSibling: a line another harbor home said, in this home's voice (a tell it got; words once
// relayed): the console shows each home's own log, where that home's own line is (look-15).
func fromSibling(x Voice) bool {
	from := collective(x.Line.From, x.shown())
	return isHarbor(x.Vessel) && strings.HasPrefix(from, "harbor·") && !strings.EqualFold(from, x.shown())
}

// isHarbor: the harbor ("harbor") or one of harbors_also ("harbor·vant"), whose blocks show its name.
func isHarbor(vessel string) bool { return vessel == "harbor" || strings.HasPrefix(vessel, "harbor·") }

// collective is a harbor's name in the collective: "harbor" in a harbor's voice is that
// harbor (vessel: harbor·laptop), "harbor-vant" is harbor·vant; any other name as it is.
func collective(name, vessel string) string {
	switch l := strings.ToLower(name); {
	case l == "harbor" && isHarbor(vessel):
		return vessel
	case strings.HasPrefix(l, "harbor-"):
		return "harbor·" + name[len("harbor-"):]
	}
	return name
}

// vesselColours are the colours a vessel may have of its own (256-colour
// codes, for a dark terminal and a light one): soft, and none of the other
// speakers' (the captain, the harbor, islands, deckhands, the sea). The first is the
// carrier's vessel colour.
var vesselColours = [][2]int{
	{176, 91},  // heather
	{174, 131}, // rose
	{147, 61},  // lavender
	{216, 166}, // peach
	{151, 65},  // sage
	{183, 97},  // lilac
	{187, 101}, // khaki
	{181, 95},  // dusty rose
	{189, 104}, // periwinkle
	{141, 93},  // purple
	{175, 133}, // mauve
	{146, 60},  // steel
	{204, 161}, // hot pink
	{209, 166}, // coral
}

// vesselColour is the vessel's own colour as an SGR code: the same for the
// same name every time, so each vessel (each of the crew) is known by it.
func vesselColour(name string, light bool) string {
	h := fnv.New32a()
	h.Write([]byte(strings.ToLower(strings.TrimSpace(name))))
	c := vesselColours[h.Sum32()%uint32(len(vesselColours))]
	if light {
		return sgr("38", c[1])
	}
	return sgr("38", c[0])
}

// ownColour paints a vessel's block (bar and name) in the vessel's own colour
// instead of the one colour the carrier gives every vessel.
func ownColour(rows []string, name string, light bool) []string {
	from, to := spVessel.Colour(light), vesselColour(name, light)
	if from == to {
		return rows
	}
	re := strings.NewReplacer(from+"m", to+"m", from+";", to+";")
	for i, row := range rows {
		rows[i] = re.Replace(row)
	}
	return rows
}
