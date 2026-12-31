package deck

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/havluma/carrier/stream"
	"github.com/havluma/carrier/term"
	"github.com/havluma/maren/internal/caller"
)

// The sea in the stream: the news maren hears (a pull request merged, checks
// red or green, an island that asks, a deckhand back, a wait met, a friend
// back) comes as blocks of the sea's colour with what, which island and what
// came of it; what runs now (an island's turn, a deckhand's chore) is a live
// block in the region that changes in place and folds to one line when it is
// done; and one dim horizon line above the box says what runs, the next tide
// and what waits for the captain. All of it is pushed (Config.Follow): the news line
// by line, the state whole each time it changed.

// SeaEvent is something that happened in the sea, as the stream shows it.
type SeaEvent struct {
	At     time.Time
	Who    string // "Cruciblestad (#148, PR #149)", "deckhand stream-look": the island's name first
	What   string // "its pull request was merged"
	Detail string // the one line of result, or more; may have line breaks
}

// LiveItem is an island or a deckhand that runs now, or one that ended since
// the last look (Done).
type LiveItem struct {
	Key      string // the same for the same run
	Deckhand bool   // a deckhand's chore (else an island)
	Vessel   bool   // a repo vessel's turn: the vessel's own colour, as its voice
	Name     string // "Gullcove (#148)", "stream-look"
	What     string // what it is and why
	Step     string // its latest step
	Since    time.Time

	Done   bool          // it ended: its live block folds to one line
	OK     bool          // it ended well
	Took   time.Duration // how long it ran
	Result string        // what came of it, in one line
}

// Sea is the state of the sea as it is pushed (and the news, in a test).
type Sea struct {
	Events  []SeaEvent `json:",omitempty"` // news, oldest first
	Live    []LiveItem // what runs now, and what ended since the console looked first
	Waiting []string   // islands that wait for the captain (an open question, "needs you")
	Tide    string     // the harbor's next tide of its own ("Thu 14:00"), "" none
	Ready   string     // a new maren that is built and waits to swap in, "" none
	Needs   []string   `json:",omitempty"` // what needs the captain (the harbor's needs.md, needs.go), pinned above the box
}

// seaParts is the parts of a sea block: what happened (bold, with who it
// happened to first) and then its detail, whole.
func seaParts(e SeaEvent) []part {
	head := strings.TrimSpace(e.What)
	if who := strings.TrimSpace(e.Who); who != "" && head != "" {
		head = who + " · " + head
	} else if who != "" {
		head = who
	}
	var parts []part
	if head != "" {
		parts = append(parts, part{Text: head, Style: "1"})
	}
	if strings.TrimSpace(e.Detail) != "" {
		parts = append(parts, part{Text: e.Detail})
	}
	return parts
}

// takeSea takes news and state: all the events come in one print, however many.
func (m *Model) takeSea(s Sea) {
	m.takeEvents(s.Events)
	m.takeLive(s)
}

// takeEvents prints the news (not while the harbor streams its own answer: it comes after).
func (m *Model) takeEvents(evs []SeaEvent) {
	if !m.busy() {
		m.printEvents(evs)
	} else {
		m.lateEvents = append(m.lateEvents, evs...)
	}
}

func (m *Model) printEvents(evs []SeaEvent) {
	if len(evs) == 0 {
		return
	}
	now := m.now()
	who := m.person()
	evs = append([]SeaEvent(nil), evs...)
	m.printKind(func(r renderer) []string { // a block of each, a blank row first
		var rows []string
		for _, e := range evs {
			rows = append(rows, liveEvent(r, who, e, now)...)
		}
		return rows
	}, kVessel)
	m.open = 0
}

// takeLive keeps what runs now as live blocks and folds what ended, once.
func (m *Model) takeLive(s Sea) {
	var running []LiveItem
	var folds []LiveItem
	for _, it := range s.Live {
		if !it.Done {
			running = append(running, it)
			continue
		}
		if k := fmt.Sprint(it.Key, "@", it.Since.UnixNano()); !m.folded[k] {
			if m.folded == nil {
				m.folded = map[string]bool{}
			}
			m.folded[k] = true
			folds = append(folds, it)
		}
	}
	if len(folds) > 0 && !m.busy() {
		m.printKind(foldRows(m.person(), folds), kVessel)
		m.open = 0
	} else {
		m.lateFolds = append(m.lateFolds, folds...)
	}
	sort.SliceStable(running, func(i, j int) bool { return running[i].Since.After(running[j].Since) }) // the newest on top
	m.live, m.waiting, m.nextTide, m.needs = running, s.Waiting, s.Tide, s.Needs
	m.horizon = m.makeHorizon()
}

// turnEnded is the whole result of an island whose turn ended with nothing more to say (cmd/deck.go).
const turnEnded = "its turn ended"

// foldRows is the chunk of what ended: a blank row, then a row for each (a bare turnEnded: none).
func foldRows(who string, items []LiveItem) chunk {
	items = append([]LiveItem(nil), items...)
	return func(r renderer) []string {
		var rows []string
		now, s := time.Now(), styles(r.Width()+1, r.Light)
		for _, it := range items {
			if it.OK && it.Result == turnEnded { // content-free: no rows
				continue
			}
			to := map[bool]string{false: who, true: "harbor"}[it.Deckhand] // a deckhand reports to the harbor
			rows = append(rows, "", s.head(grey, headName(it.Name), to, stream.Stamp(it.Since.Add(it.Took), now), "report"))
			rows = append(rows, it.coloured(r, []string{r.Fold(it.sp(), it.Name, it.OK, it.Took, it.Result)})...)
			if _, rest, _ := strings.Cut(strings.TrimSpace(it.Result), "\n"); strings.TrimSpace(rest) != "" { // no folding: the whole of what came of it
				var parts []part
				for _, l := range strings.Split(strings.TrimSpace(rest), "\n") {
					parts = append(parts, part{Text: l})
				}
				rows = append(rows, it.coloured(r, r.More(it.sp(), parts...))...)
			}
		}
		return rows
	}
}

// flushLate shows what waited for the harbor's turn to end.
func (m *Model) flushLate() {
	var vs []Voice
	for _, v := range m.lateVoices {
		if v.Vessel == "harbor" && caller.IsPerson(v.Line.From) && m.sent[v.ID] {
			continue // his own words, shown when he typed them (their id came after the line)
		}
		vs = append(vs, v)
	}
	m.printVoices(vs)
	m.printEvents(m.lateEvents)
	if len(m.lateFolds) > 0 {
		m.printKind(foldRows(m.person(), m.lateFolds), kVessel)
	}
	m.lateEvents, m.lateFolds, m.lateVoices = nil, nil, nil
	m.flush()
}

// maxLiveShare is how much of the screen's height live blocks may take.
const maxLiveShare = 2 // a half

// liveRows is the live blocks as rows of the region, the most recently
// started first, as many as fit in the share of the screen they may take.
// bare: only each block's head, its name and how long it runs (a view without drafts).
func liveRows(r renderer, items []LiveItem, now time.Time, h int, bare bool) []string {
	room := 1 << 20
	if h > 0 {
		room = max(h/maxLiveShare-5, 3) // the box (its padding rows too), the hint and the horizon stay
	}
	var out []string
	for _, it := range items {
		rows := it.coloured(r, liveBlock(r, it, now))
		if bare {
			rows = rows[:1]
		}
		if len(out)+len(rows) > room {
			if len(out) == 0 { // one block alone: its head and as much of it as the screen has
				out = append(out, rows[:min(len(rows), max(room, h-6))]...)
			}
			break
		}
		out = append(out, rows...)
	}
	return out
}

// liveBlock is a live block: what it thinks over and its latest step, both whole, wrapped at
// the console's width (nothing is cut: the captain's rule).
func liveBlock(r renderer, it LiveItem, now time.Time) []string {
	rows := r.Live(stream.Live{Sp: it.sp(), Name: it.Name, Since: it.Since}, now, "")
	bar := term.Paint(stream.Bar, it.sp().Colour(r.Light)) + " "
	add := func(text, sgr string) {
		if text = strings.Join(strings.Fields(stream.Plain(text)), " "); text == "" {
			return
		}
		wrapped := stream.Wrap(text, r.Width()-2, r.Width()-2)
		for _, row := range wrapped {
			if sgr != "" {
				row = term.Paint(row, sgr)
			}
			rows = append(rows, bar+row)
		}
	}
	add(it.What, term.Dim)
	if strings.TrimSpace(it.Step) != "" {
		add("now: "+it.Step, "")
	}
	return rows
}

// names says a few names short: "a, b, +2"; with none to say, only how many more.
func names(all []string, most int) string {
	if len(all) <= most {
		return strings.Join(all, ", ")
	}
	if most <= 0 {
		return ""
	}
	return strings.Join(all[:most], ", ") + fmt.Sprintf(", +%d", len(all)-most)
}

// of says "1 deckhand (a, b)", or "2 islands" when no names are wanted.
func of(n int, word string, all []string, most int) string {
	s := plural(n, word)
	if list := names(all, most); list != "" {
		s += " (" + list + ")"
	}
	return s
}

// makeHorizon is the horizon line: what runs now (counts and names), the
// next tide, what waits for the captain. It is made when something changed (a look,
// a turn starting or ending), not by a timer. Names are kept as long as
// everything fits the width: what waits for the captain is never the one left out.
func (m *Model) makeHorizon() string {
	var decks, isles []string
	for _, it := range m.live {
		if it.Deckhand {
			decks = append(decks, it.Name)
		} else {
			isles = append(isles, it.Name)
		}
	}
	var parts []string
	r, _ := m.colR()
	for _, most := range []int{3, 2, 1, 0} {
		parts = m.horizonParts(decks, isles, most, true)
		if utf8.RuneCountInString(strings.Join(parts, " · ")) <= r.Width() {
			break
		}
	}
	if utf8.RuneCountInString(strings.Join(parts, " · ")) > r.Width() { // still too wide: the tide goes first
		parts = m.horizonParts(decks, isles, 0, false)
	}
	return stream.Horizon(parts, r.Width())
}

func (m *Model) horizonParts(decks, isles []string, most int, tide bool) []string {
	var parts []string
	lead := "now "
	if m.busy() {
		parts = append(parts, lead+"the harbor answers")
		lead = ""
	}
	if n := len(decks); n > 0 {
		parts = append(parts, lead+of(n, "deckhand", decks, most))
		lead = ""
	}
	if n := len(isles); n > 0 {
		parts = append(parts, lead+of(n, "island", isles, most))
	}
	switch {
	case !tide:
	case m.tideVer != "" && m.tideWaits != "":
		parts = append(parts, "tide: a new maren waits ("+m.tideWaits+")")
	case m.tideVer != "":
		parts = append(parts, "tide: a new maren swaps in")
	case m.nextTide != "":
		parts = append(parts, "next tide "+m.nextTide)
	}
	switch n := len(m.waiting); {
	case n == 1:
		parts = append(parts, "1 waits for you ("+m.waiting[0]+")")
	case n > 1 && most > 0:
		parts = append(parts, fmt.Sprintf("%d wait for you (%s)", n, names(m.waiting, min(most, 2))))
	case n > 1:
		parts = append(parts, fmt.Sprintf("%d wait for you", n))
	}
	return parts
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// above is the footer around the box: live are the live blocks over the box,
// below the horizon line and the pinned needs under it, the last rows of the
// screen (a footer that never moves). The rows are made again only when
// something they show changed (the live items, the size, the horizon, the
// needs, the second their "running 3m" is counted in): a key does not lay out
// the live blocks again.
func (m *Model) above() (live, below []string) {
	sec := m.now().Unix()
	if m.aboveRows != nil && m.aboveW == m.w && m.aboveH == m.h && m.aboveSec == sec && m.aboveHzn == m.horizon && slices.Equal(m.aboveNeed, m.needs) && slices.Equal(m.aboveLive, m.live) {
		return slices.Clip(m.aboveRows), slices.Clip(m.belowRows)
	}
	r, pad := m.colR() // the jobs and the horizon in the messages' column (look-13)
	live = liveRows(r, m.live, m.now(), m.h, !m.shows(kDraft))
	if !m.shows(kVessel) && len(m.live) > 0 { // only chat: one line of how many work (look-18)
		live = []string{term.Paint(fmt.Sprintf("now %d at work", len(m.live)), term.Dim)}
	}
	below = []string{}
	if m.horizon != "" {
		below = append(below, m.horizon)
	}
	below = append(below, needsRows(m.needs, r.Width(), m.r.Light)...) // pinned: what the captain must do (style-3)
	live = append([]string{}, live...)
	for _, rows := range [][]string{live, below} {
		for i, l := range rows {
			if l != "" {
				rows[i] = pad + l
			}
		}
	}
	m.aboveRows, m.belowRows, m.aboveW, m.aboveH, m.aboveSec, m.aboveHzn = live, below, m.w, m.h, sec, m.horizon
	m.aboveNeed = slices.Clone(m.needs)
	m.aboveLive = slices.Clone(m.live)
	return slices.Clip(live), slices.Clip(below)
}

// sp is the speaker of a live item: the deckhand's colour or the island's.
func (it LiveItem) sp() speaker {
	if it.Vessel {
		return spVessel
	}
	if it.Deckhand {
		return spDeckhand
	}
	return spIsland
}

// coloured paints a repo vessel's rows in its own colour, as its voice is.
func (it LiveItem) coloured(r renderer, rows []string) []string {
	if !it.Vessel {
		return rows
	}
	return ownColour(rows, it.Name, r.Light)
}
