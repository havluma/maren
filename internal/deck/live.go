package deck

import (
	"hash/fnv"
	"strings"
	"time"

	"github.com/havluma/carrier/msg"
	"github.com/havluma/carrier/stream"
	"github.com/havluma/carrier/term"
	"github.com/havluma/carrier/width"
	"github.com/havluma/maren/internal/caller"
	"github.com/havluma/vessel"
)

// The live console's blocks in the captain's looks (Chosen), drawn by styles as maren look draws
// them, a blank row first; each says its kind without colour too.

// The talk with the captain is a chat (look-11): his words and the answers to him one shape, a bar "▌"
// at their left (his colour, white-ish for the harbor); the chatter between them plain text over
// the whole column, its head first.

// gut codes a block's head row (rows[0], drawn with the head hd) for the gutter (see gutter):
// wide is that row when the head sits in the left margin ("": none, the head beside the next row).
func gut(rows []string, hd, wide string) []string {
	rows[0] = "\x01" + hd + "\x01" + wide + "\x01" + rows[0]
	return rows
}

// liveWords: the person's words (who: the name shown for them): "<who>  HH:MM", the name bold in his
// colour, then his words bold, a bar "▌" in his colour at their left; no box, no band.
func liveWords(r renderer, who string, at, now time.Time, text string) []string {
	return said(r, personHue, who, at, now, text)
}

// said: words in colour c, the shape of liveWords: a bare head "<who>  HH:MM", the text bold, "▌" at its left.
func said(r renderer, c [2]int, who string, at, now time.Time, text string) []string {
	s := styles(r.Width()+1, r.Light)
	hd := term.Paint(strings.ToLower(who), term.Bold+";"+s.fg(c)) + "  " + term.Paint(stream.Stamp(at, now), term.Dim)
	rows := s.bar(c, "▌", hd, text, term.Bold)
	rows[0] = hd // the head as "<who>  HH:MM", bare like every head
	return append([]string{""}, gut(rows, hd, "")...)
}

// liveReply: the harbor's answer to the captain (re: …): the shape of his words (said), white-ish, no box, no band.
func liveReply(r renderer, _, from string, at, now time.Time, text string) []string {
	if l := strings.ToLower(from); isHarbor(l) || strings.HasPrefix(l, "harbor-") { // one voice, many homes: "harbor"
		from = "harbor"
	}
	return said(r, laptop, from, at, now, text)
}

// voice is a speaker's own colour (the captain, 16:08: colour for who speaks to whom): the captain blue, the
// harbor teal (laptop) or pink (vant), the sea grey, any other vessel, island or deckhand its own.
func voice(name string) [2]int {
	switch l := strings.ToLower(strings.TrimSpace(name)); {
	case caller.IsPerson(l) || l == "you":
		return personHue
	case l == "harbor·vant" || l == "harbor-vant":
		return vant
	case isHarbor(l) || strings.HasPrefix(l, "harbor-"):
		return laptop
	case l == "" || l == "sea" || l == "tide":
		return grey
	}
	h := fnv.New32a()
	h.Write([]byte(strings.ToLower(strings.TrimSpace(name))))
	return vesselColours[h.Sum32()%uint32(len(vesselColours))]
}

// voiced is a head "<from> → <to>  <when>  <label>": each name in its own voice, the arrow and the rest dim.
func voiced(s sty, name, when, label string) string {
	var ps []string
	for _, n := range strings.Split(name, " "+msg.Arrow+" ") {
		ps = append(ps, term.Paint(n, s.fg(voice(n))))
	}
	return strings.Join(ps, term.Paint(" "+msg.Arrow+" ", term.Dim)) + "  " + quiet(s, strings.TrimSuffix(when+"  "+label, "  "))
}

// quiet paints a head's time and label dim, a turn's cause after "↳ " in sea grey, whole.
func quiet(s sty, t string) string {
	if t, cause, ok := strings.Cut(t, "↳ "); ok {
		return term.Paint(t, term.Dim) + term.Paint("↳ "+cause, s.fg(grey))
	}
	return term.Paint(t, term.Dim)
}

// caused adds a turn's cause to a head's label: "made  ↳ wake 3"; none: the label as it is.
func caused(label, cause string) string {
	return strings.TrimPrefix(strings.TrimSuffix(label+"  ↳ "+cause, "  ↳ "), "  ")
}

// sender is the first name of a head "<from> → <to>".
func sender(name string) string { from, _, _ := strings.Cut(name, " "+msg.Arrow+" "); return from }

// Ranking the stream for the captain (the all view): what he must act on is loud (an accent bar at the
// left of every row, the head marked in the accent), routine sea news quiet (faint grey, whole).

// actPerson is the harbor's person (Config.HarborPerson, default vessel.DefaultPerson) as act-on
// lines name it after "⌛"; New sets it.
var actPerson = vessel.DefaultPerson

// actOn: a line the captain must act on: its text holds "⌛ <person>" or "⌛<person>".
func actOn(text string) bool {
	return strings.Contains(text, "⌛ "+actPerson) || strings.Contains(text, "⌛"+actPerson)
}

// loud: a block to act on, the accent bar "▌" at the left of each row, "⌛ act" before its head.
func loud(s sty, hd, text string) []string {
	hd = term.Paint("⌛ act", term.Bold+";"+s.fg(orange)) + "  " + hd
	return append([]string{""}, gut(s.bar(orange, "▌", hd, text, ""), hd, "")...)
}

// liveTalk: talk between harbors and vessels, plain under a quiet grey head; from one vessel
// to another (the captain not one of the names) a side lane (lane).
func liveTalk(r renderer, _, name, label string, at, now time.Time, text string) []string {
	s := styles(r.Width()+1, r.Light)
	hd := voiced(s, name, stream.Stamp(at, now), label)
	if actOn(text) {
		return loud(s, hd, text)
	}
	if strings.Contains(name, " "+msg.Arrow+" ") && !withPerson(name) { // its time and label in the margin, or a row of their own above the lane
		hd = quiet(s, strings.TrimSuffix(stream.Stamp(at, now)+"  "+label, "  "))
		return append([]string{""}, gut(append([]string{laneIn + hd}, lane(s, r.Width()+1, name, text)...), hd, "")...)
	}
	return append([]string{""}, gut(s.bar(grey, "", hd, text, ""), hd, "")...)
}

// withPerson: a head "<from> → <to>" with the captain (or "you") one of its names.
func withPerson(name string) bool {
	for _, n := range strings.Split(name, " "+msg.Arrow+" ") {
		if voice(n) == personHue {
			return true
		}
	}
	return false
}

// laneIn is the side lane's indent.
const laneIn = "    "

// lane: talk between vessels (console look slice 2) as a side lane: every row indented 4 columns
// (laneIn), the text dim, its head "sender ▸ receiver: text", each name in its own voice. Nothing
// cut (the captain's rule): wrapped rows indented too, a code line whole.
func lane(s sty, cols int, name, text string) []string {
	in := max(cols, 40) - 5 - len(laneIn)
	var ps []string
	for _, n := range strings.Split(name, " "+msg.Arrow+" ") {
		ps = append(ps, term.Paint(n, s.fg(voice(n))))
	}
	cur := laneIn + strings.Join(ps, term.Paint(" ▸ ", term.Dim)) + term.Paint(":", term.Dim) // the head, waiting for its first text
	first := in - width.String(strings.ReplaceAll(name, " "+msg.Arrow+" ", " ▸ ")) - 2
	var rows []string
	fenced := false
	for _, l := range strings.Split(stream.Plain(text), "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			fenced = !fenced
		} else if isCode(l, fenced) {
			if cur != "" {
				rows, cur = append(rows, cur), ""
			}
			rows = append(rows, laneIn+term.Paint(l, term.Dim))
			continue
		}
		w := in
		if cur != "" {
			w = max(first, 1)
		}
		for _, p := range stream.Wrap(strings.NewReplacer("**", "").Replace(l), w, in) {
			switch {
			case cur != "":
				rows, cur = append(rows, cur+" "+term.Paint(p, term.Dim)), ""
			case p == "":
				rows = append(rows, "")
			default:
				rows = append(rows, laneIn+term.Paint(p, term.Dim))
			}
		}
	}
	if cur != "" {
		rows = append(rows, cur)
	}
	return rows
}

// liveSame: a turn's report word for word its draft just above: its head only, "↑ same as draft".
func liveSame(r renderer, name string, at, now time.Time) []string {
	s := styles(r.Width()+1, r.Light)
	return []string{"", s.head(grey, name, "", stream.Stamp(at, now), "report  ↑ same as draft")}
}

// liveQuestion: a question or a need for the captain, plain under an orange head marked ?, the accent bar
// at its left, the head on the accent band.
func liveQuestion(r renderer, name, label string, at, now time.Time, text string) []string {
	s := styles(r.Width()+1, r.Light)
	hd := term.Paint("?", term.Bold+";"+s.fg(orange)) + " " + s.head(orange, name, "", stream.Stamp(at, now), "question · "+label)
	return tint(append([]string{""}, gut(s.bar(orange, "▌", hd, text, ""), hd, "")...), "ask")
}

// liveDraft: a turn's words in full, dim grey (background), no italic, plain, "~ draft  ↳ <cause>"; more: no head.
// On a light terminal the grey alone (dim would fade it into the background), as for news.
func liveDraft(r renderer, name, cause string, at, now time.Time, text string, more bool) []string {
	s := styles(r.Width()+1, r.Light)
	hd := voiced(s, name, stream.Stamp(at, now), caused("~ draft", cause))
	faint := s.fg(grey)
	if !r.Light {
		faint = term.Dim + ";" + faint
	}
	rows := gut(s.bar(grey, "", hd, text, faint), hd, "")
	if more {
		return rows[1:]
	}
	return append([]string{""}, rows...)
}

// liveEvent: news of the sea, "<name> → <who>  <time>  news", then its line, routine so faint grey
// and whole; one that holds "⌛ <person>" loud.
func liveEvent(r renderer, who string, e SeaEvent, now time.Time) []string {
	s := styles(r.Width()+1, r.Light)
	text := strings.Trim(strings.Join(strings.Fields(e.What+" · "+e.Detail), " "), " ·")
	if actOn(text) {
		return loud(s, s.head(grey, headName(e.Who), who, stream.Stamp(e.At, now), "news"), text)
	}
	// faint: dim grey on a dark terminal; on a light one dim would fade the grey
	// into the background (light grey on white), so the grey alone, quieter still.
	names, faint := headName(e.Who), s.fg(grey)
	if !r.Light {
		faint = term.Dim + ";" + faint
	}
	if who != "" {
		names += " " + msg.Arrow + " " + who
	}
	hd := term.Paint(names+"  "+stream.Stamp(e.At, now)+"  news", faint)
	return append([]string{""}, gut(s.bar(grey, "", hd, text, faint), hd, "")...)
}

// headName is a name for a head, kept short (24 columns, whatever the width) so the head fits a narrow row.
func headName(name string) string {
	return width.Clip(firstNonEmpty(strings.Join(strings.Fields(name), " "), "sea"), 24)
}
