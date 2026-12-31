package deck

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/havluma/carrier/msg"
	"github.com/havluma/carrier/width"
)

// unframed is boxLines without the border (the old shape): look-10 is about where the rows are.
func unframed(lines []string, row, col int) ([]string, int, int) {
	out := []string{lines[0]}
	for _, l := range lines[3 : len(lines)-2] { // not the edges and the blank padding rows
		s := strip(l)
		i := strings.Index(s, "│  ")
		out = append(out, s[:i]+strings.TrimRight(strings.TrimSuffix(s[i+len("│  "):], "  │"), " "))
	}
	return out, row - 2, col - 3
}

// look-10: at 200 columns the input box (its hint row, its prompt, every wrapped row) starts at
// the messages' column's left edge, no wider than it, the cursor right; at 100 columns, at col 0.
func TestLook10BoxInTheColumn(t *testing.T) {
	for _, w := range []int{200, 100} {
		var buf bytes.Buffer
		m := New(Config{})
		m.attach(&buf, w)
		m.onNews([]News{{Voice: &Voice{Vessel: "wick", ID: "2", Line: msg.Voice{Time: time.Now(), Message: msg.Message{Kind: msg.Tell, From: "wick", To: "harbor", Text: "TALK"}}}}})
		left := -1
		for _, l := range strings.Split(strip(m.restream()), "\n") {
			if i := strings.Index(l, "wick ▸ harbor: TALK"); i >= 0 { // look slice 2: a lane, 4 in from the column (look1: its time in the margin)
				left = width.String(l[:i]) - 4
			}
		}
		if want := map[int]int{200: 45, 100: 0}[w]; left != want {
			t.Fatalf("%d cols: the message column starts at %d, not %d", w, left, want)
		}
		m.box.Insert("short")
		lines, row, col := unframed(m.boxLines())
		if !strings.HasPrefix(strip(lines[0]), strings.Repeat(" ", left)+"Enter speaks") {
			t.Errorf("%d cols: the hint row is not at %d: %q", w, left, strip(lines[0]))
		}
		p := strip(m.box.Prompt)
		if l := strip(lines[row]); !strings.HasPrefix(l, strings.Repeat(" ", left)+p+"short") || col != left+width.String(p)+5 {
			t.Errorf("%d cols: the prompt row %q, cursor col %d, the column at %d", w, l, col, left)
		}
		m.box.Insert(" first line\n" + strings.Repeat("wave after wave ", 30) + "END")
		lines, row, col = unframed(m.boxLines())
		if len(lines) < 4 {
			t.Fatalf("%d cols: a long input is not wrapped: %q", w, lines)
		}
		widest := 0
		for _, l := range lines[1:] {
			l = strip(l)
			widest = max(widest, width.String(l))
			pad := strings.Repeat(" ", left)
			if lw := width.String(l); lw > left+min(w, colW)-1 || !strings.HasPrefix(l, pad+p) && !strings.HasPrefix(l, pad+strings.Repeat(" ", width.String(p))) {
				t.Errorf("%d cols: a box row is %d wide or not in the column: %q", w, lw, l)
			}
		}
		if widest < left+min(w, colW)-20 {
			t.Errorf("%d cols: the box wraps narrower than the column: %d", w, widest)
		}
		if l := strip(lines[row]); !strings.HasSuffix(l, "END") || col != width.String(l) {
			t.Errorf("%d cols: the cursor at the end is at col %d, its row %q (%d wide)", w, col, l, width.String(l))
		}
	}
}
