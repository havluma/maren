package deck

import (
	"cmp"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/havluma/carrier/msg"
	"github.com/havluma/carrier/stream"
	"github.com/havluma/carrier/term"
	"github.com/havluma/carrier/width"
	"github.com/havluma/maren/internal/caller"
	"github.com/havluma/vessel"
)

// Chosen is the captain's look of each kind, in the order Look prints them (maren look, 26 Nov):
// words A, answer A, talk A, draft B, question A, news/made/events B: the live console's
// (live.go), marked by Look.
const Chosen = "AAABAB"

var (
	laptop, vant, keeper               = [2]int{80, 30}, [2]int{213, 127}, [2]int{114, 28} // teal, pink, leaf green
	personHue, orange, grey, sky, cool = [2]int{110, 25}, [2]int{208, 166}, [2]int{245, 243}, [2]int{75, 26}, [2]int{109, 66}
	white                              = [2]int{255, 16} // the harbor's answer to the captain
)

const thin, round, heavy = "┌┐└┘─│", "╭╮╰╯─│", "┏┓┗┛━┃"

// accentBg is the one band (256 colours: a dark terminal, a light one), for what needs the captain:
// a question to him and the harbor's answer; every other head is quiet, with no band.
var accentBg = [2]int{94, 223} // dark amber: amber = needs you (was red 52, the captain asked at 16:08 what it meant)

// wordsSGR: the captain's words in the sample, a filled background of their own fore colour.
const wordsSGR = "48;5;24;38;5;255"

// sgr is a colour as an SGR fore code ("38") or background ("48"), 256 colours.
func sgr(fb string, c int) string { return fmt.Sprintf("%s;5;%d", fb, c) }

// upFirst is s with its first letter upper case ("the captain" -> "The captain").
func upFirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}

// wrow is a row of a block's text; code: a command or code line, kept whole and unframed.
type wrow struct {
	s    string
	code bool
}

var (
	codeWords = strings.Fields("az git gh cd ssh scp curl maren docker kubectl npm sudo")
	envSet    = regexp.MustCompile(`^[A-Z][A-Z0-9_]*=`)
)

// isCode: a line that looks like a command or code (a known command word first, TAG=, ./, four
// spaces of indent, or inside ``` fences), so it is not wrapped nor framed and copies cleanly.
func isCode(l string, fenced bool) bool {
	t := strings.TrimSpace(l)
	w, _, _ := strings.Cut(t, " ")
	return t != "" && (fenced || strings.HasPrefix(l, "    ") || strings.HasPrefix(t, "./") ||
		slices.Contains(codeWords, w) || envSet.MatchString(t))
}

// sty is how the looks are drawn, for Look and the live console alike.
type sty struct {
	fg       func(c [2]int) string
	head     func(c [2]int, from, to, when, label string) string // to "": no arrow
	bar, box func(c [2]int, mark, hd, text, style string) []string
	fill     func(sgr, hd, text string) []string
	line     func(c [2]int, mark, when, kind, text string) []string
}

// styles draws the looks in cols columns, for a dark or a light terminal.
func styles(cols int, light bool) sty {
	in := max(cols, 40) - 5
	shade := map[bool]int{false: 0, true: 1}[light] // 256 colours: dark terminal, light one
	fg := func(c [2]int) string { return sgr("38", c[shade]) }
	head := func(c [2]int, from, to, when, label string) string { // the names as written, in c (grey: quiet), the rest dim
		names := strings.TrimSuffix(from+" "+msg.Arrow+" "+to, " "+msg.Arrow+" ")
		return term.Paint(names, fg(c)) + "  " + term.Paint(strings.TrimSuffix(when+"  "+label, "  "), term.Dim)
	}
	pad := func(s string) string { return s + strings.Repeat(" ", max(in-width.String(s), 0)) }
	wrap := func(text string) (rows []wrow) { // every line, no marks of bold; a code line whole (see isCode)
		fenced := false
		for _, l := range strings.Split(stream.Plain(text), "\n") {
			if strings.HasPrefix(strings.TrimSpace(l), "```") {
				fenced = !fenced
			} else if isCode(l, fenced) {
				rows = append(rows, wrow{l, true})
				continue
			}
			for _, r := range stream.Wrap(strings.NewReplacer("**", "").Replace(l), in, in) {
				rows = append(rows, wrow{s: r})
			}
		}
		return rows
	}
	bar := func(c [2]int, mark, hd, text, style string) []string { // a mark at the left of each row ("": none)
		m := ""
		if mark != "" {
			m = term.Paint(mark, fg(c)) + " "
		}
		rows := []string{m + hd}
		for _, l := range wrap(text) {
			if l.code {
				rows = append(rows, term.Paint(l.s, style)) // no bar: a copy takes the command only
				continue
			}
			rows = append(rows, m+term.Paint(l.s, style))
		}
		return rows
	}
	box := func(c [2]int, e, hd, text, style string) []string { // e: the edges "╭╮╰╯─│"
		edge, col := strings.Split(e, ""), fg(c)
		rows := []string{term.Paint(edge[0]+edge[4]+" ", col) + hd + term.Paint(" "+strings.Repeat(edge[4], max(in-width.String(hd)-1, 0))+edge[1], col)}
		for _, l := range wrap(text) {
			if l.code { // no edges, no padding: the terminal wraps it softly
				rows = append(rows, term.Paint(l.s, style))
				continue
			}
			rows = append(rows, term.Paint(edge[5], col)+" "+term.Paint(pad(l.s), style)+" "+term.Paint(edge[5], col))
		}
		return append(rows, term.Paint(edge[2]+strings.Repeat(edge[4], in+2)+edge[3], col))
	}
	fill := func(sgr, hd, text string) []string { // a filled background, its own fore colour
		rows := []string{"  " + hd}
		for _, l := range wrap(text) {
			if l.code {
				rows = append(rows, term.Paint(l.s, sgr))
				continue
			}
			rows = append(rows, term.Paint(" "+pad(l.s)+" ", sgr))
		}
		return rows
	}
	line := func(c [2]int, mark, when, kind, text string) []string {
		return []string{term.Paint(mark+" "+when+" ", fg(c)) + term.Paint(kind, term.Bold+";"+fg(c)) + term.Paint(" · "+text, fg(c))}
	}
	return sty{fg, head, bar, box, fill, line}
}

// Look writes a sample of each kind of message as A and as B, invented text, for the captain to
// choose from (maren look), his choice marked. Heads say the kind in words. cols: the
// terminal's width; the samples are at most 100 wide, the ranked stream in the console's column.
// person: the harbor's [vessel] person the samples name ("": vessel.DefaultPerson).
func Look(w io.Writer, cols int, light bool, person string) {
	p := cmp.Or(strings.TrimSpace(person), vessel.DefaultPerson)
	ref := caller.PersonRef(p)
	defer func(old string) { actPerson = old }(actPerson)
	actPerson = p // the sample's act-on line is loud
	now, s := time.Now(), styles(min(cols, 100), light)
	at := func(h, m int) string {
		return stream.Stamp(time.Date(now.Year(), now.Month(), now.Day(), h, m, 0, 0, time.Local), now)
	}
	fg, head, bar, box, fill, line := s.fg, s.head, s.bar, s.box, s.fill, s.line
	said, answer := "can the sample show the drafts too? I want to see them next to the answers.", "Yes: a draft stays dim above its answer, and the answer gets a box of its own."
	draft, question := "looking at how the stream places a turn's words…", "Should a draft fold away once its answer is in, or stay as it is?"
	looks := []struct {
		kind, a, b   string
		rowsA, rowsB []string
	}{
		{upFirst(ref) + "'s words", "a filled background, white on deep blue", "light blue fill, dark text",
			fill(wordsSGR, head(personHue, p, "harbor·laptop", at(11, 40), "› said"), said),
			fill("48;5;153;38;5;16", head(personHue, p, "harbor·laptop", at(11, 40), "› said"), said)},
		{"answer to " + ref, "a bordered box, bright", "a heavy box in a brighter hue",
			box(laptop, round, head(laptop, "harbor·laptop", p, at(11, 41), "answer"), answer, term.Bold),
			box(sky, heavy, head(sky, "harbor·laptop", p, at(11, 41), "answer"), answer, term.Bold)},
		{"talk between harbors and vessels", "a thin bar: laptop teal, vant pink, keepers and islands green", "the same hues, a thin box",
			append(append(bar(laptop, "│", head(laptop, "harbor·laptop", "harbor·vant", at(11, 42), "talk"), "please build look-5 when look-4 is in.", ""),
				bar(vant, "│", head(vant, "harbor·vant", "harbor·laptop", at(11, 43), "talk"), "on it; the oar is cloning now.", "")...),
				bar(keeper, "│", head(keeper, "keeper", "harbor·laptop", at(11, 44), "talk"), "island-3 is awake again.", "")...),
			append(append(box(laptop, thin, head(laptop, "harbor·laptop", "harbor·vant", at(11, 42), "talk"), "please build look-5 when look-4 is in.", ""),
				box(vant, thin, head(vant, "harbor·vant", "harbor·laptop", at(11, 43), "talk"), "on it; the oar is cloning now.", "")...),
				box(keeper, thin, head(keeper, "keeper", "harbor·laptop", at(11, 44), "talk"), "island-3 is awake again.", "")...)},
		{"draft", "dim, no box, labelled draft", "dim grey behind a dotted bar, no italic",
			bar(grey, " ", head(grey, "harbor·laptop", p, at(11, 41), "draft"), draft, term.Dim),
			bar(grey, "┊", head(grey, "harbor·laptop", p, at(11, 41), "~ draft"), draft, term.Dim+";"+fg(grey))},
		{"question for " + ref, "an orange box marked ?", "an orange bar with a ? badge",
			box(orange, round, term.Paint("?", term.Bold+";"+fg(orange))+" "+head(orange, "harbor·laptop", p, at(11, 45), "question"), question, ""),
			bar(orange, "▌", term.Paint(" ? ", term.Reverse+";"+term.Bold+";"+fg(orange))+" "+head(orange, "harbor·laptop", p, at(11, 45), "question"), question, "")},
		{"news, made, events", "one small grey line", "an arrow, the kind in bold, a cooler grey",
			append(append(line(grey, "·", at(11, 46), "news", "harbor·vant: the tide is in"), line(grey, "·", at(11, 47), "made", "backend: 3 files, tests pass")...), line(grey, "·", at(11, 48), "event", "island-3 woke")...),
			append(append(line(cool, "→", at(11, 46), "news", "harbor·vant: the tide is in"), line(cool, "→", at(11, 47), "made", "backend: 3 files, tests pass")...), line(cool, "→", at(11, 48), "event", "island-3 woke")...)},
	}
	fmt.Fprintln(w, term.Paint("maren look: a sample of each kind of message (invented text). Choose A or B for each.", term.Bold))
	for k, l := range looks {
		for i, rows := range [][]string{l.rowsA, l.rowsB} {
			chosen := map[bool]string{true: " ✓ chosen, the console's"}[Chosen[k] == "AB"[i]]
			fmt.Fprintln(w, "\n"+term.Paint(fmt.Sprintf("%s · %s: %s%s", "AB"[i:i+1], l.kind, []string{l.a, l.b}[i], chosen), term.Dim))
			fmt.Fprintln(w, strings.Join(rows, "\n"))
		}
	}
	// The live stream ranked (the all view), as the console draws it: one of each kind.
	r, t, pad := renderer{W: cols, Light: light}, now.Add(-3*time.Minute), ""
	r.W, pad = column(cols, false)
	fmt.Fprintln(w, "\n"+term.Paint("Ranked · the live stream: act on (a bar), routine (faint), answers to "+ref+" (roomy), talk (compact)", term.Dim))
	for _, l := range gutter(slices.Concat(
		liveWords(r, p, t, now, said),
		liveQuestion(r, "harbor·laptop "+msg.Arrow+" "+p, "ask", t, now, question),
		liveTalk(r, "harbor·vant", "harbor·vant "+msg.Arrow+" harbor·laptop", "tell", t, now, "PR #281 is green; ⌛ "+p+" to merge it."),
		liveEvent(r, p, SeaEvent{At: t, Who: "deckhand rank", What: "started", Detail: "slice rank"}, now),
		liveEvent(r, p, SeaEvent{At: t, Who: "CI havluma/maren #281", What: "running"}, now),
		liveReply(r, p, "harbor", t, now, answer+"\n\nRoutine lines stay, only quieter; what waits on you has a bar."),
		liveTalk(r, "harbor·laptop", "harbor·laptop "+msg.Arrow+" harbor·vant", "talk", t, now, "on it; the oar is cloning now."),
	), r.W, pad, band(light)) {
		fmt.Fprintln(w, l)
	}
}
