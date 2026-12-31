package deck

import (
	"os"
	"strings"
	"time"

	"github.com/havluma/carrier/stream"
	"github.com/havluma/carrier/term"
	"github.com/havluma/carrier/width"
)

// What needs the captain, pinned above the box (style-3): the harbor writes and clears its
// needs.md, maren only reads it. Each line that is not empty and not a # comment is one
// need; no file, or no such line, is no row. The file is read again on the sea's beat
// (cmd/deck.go deckSea), only when its time or size changed, and comes in Sea.Needs.

// NeedsFile reads a needs.md again only when it changed.
type NeedsFile struct {
	Path  string
	mod   time.Time
	size  int64
	seen  bool
	needs []string
}

// Read gives the needs in the file now (nil: none, or no file).
func (f *NeedsFile) Read() []string {
	st, err := os.Stat(f.Path)
	if err != nil {
		f.seen, f.needs = false, nil
		return nil
	}
	if f.seen && st.ModTime().Equal(f.mod) && st.Size() == f.size {
		return f.needs
	}
	b, err := os.ReadFile(f.Path)
	if err != nil {
		f.seen, f.needs = false, nil
		return nil
	}
	f.seen, f.mod, f.size, f.needs = true, st.ModTime(), st.Size(), ParseNeeds(string(b))
	return f.needs
}

// ParseNeeds is the needs in a needs.md's text: each line not empty and not a # comment.
func ParseNeeds(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		l = strings.TrimSpace(strings.Map(func(r rune) rune {
			if r == '\t' {
				return ' '
			}
			if r < 0x20 || r == 0x7f { // no escapes from a file onto the terminal
				return -1
			}
			return r
		}, l))
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		out = append(out, l)
	}
	return out
}

// needsRows are the pinned rows: "⚑ needs you · …" each, wrapped to w (never cut, the captain at 16:40:
// the rows after the first indented by 2), in the amber of what runs now (the deckhand's
// colour); the ⚑ says it without the colour too. Every need gets its rows, none is counted
// away (the captain, 4 Dec 09:16: a hidden need may be the important one).
func needsRows(needs []string, w int, light bool) []string {
	if len(needs) == 0 {
		return nil
	}
	look := stream.Palette[spDeckhand]
	c := look.Dark
	if light {
		c = look.Light
	}
	var rows []string
	paint := func(s string) {
		for _, l := range wrapNeed(s, w) {
			rows = append(rows, term.Paint(l, sgr("38", c)))
		}
	}
	for _, n := range needs {
		paint("⚑ needs you · " + n)
	}
	return rows
}

// wrapNeed wraps s to w at spaces, the rows after the first indented by 2; a word wider
// than its row is split by rune width. Nothing is cut (w <= 0: one row).
func wrapNeed(s string, w int) []string {
	if w <= 0 || width.String(s) <= w {
		return []string{s}
	}
	const indent = "  "
	var out []string
	cur, curW := "", 0
	avail := func() int {
		if len(out) == 0 {
			return w
		}
		return max(w-len(indent), 1)
	}
	flush := func() {
		if len(out) > 0 {
			cur = indent + cur
		}
		out = append(out, cur)
		cur, curW = "", 0
	}
	for _, word := range strings.Fields(s) {
		ww := width.String(word)
		if cur != "" && curW+1+ww <= avail() {
			cur, curW = cur+" "+word, curW+1+ww
			continue
		}
		if cur != "" {
			flush()
		}
		if ww <= avail() {
			cur, curW = word, ww
			continue
		}
		for _, r := range word { // longer than a row: split by rune width
			rw := width.Rune(r)
			if curW > 0 && curW+rw > avail() {
				flush()
			}
			cur, curW = cur+string(r), curW+rw
		}
	}
	if cur != "" {
		flush()
	}
	return out
}
