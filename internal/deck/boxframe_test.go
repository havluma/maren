package deck

import (
	"bytes"
	"strings"
	"testing"

	"github.com/havluma/carrier/width"
)

// the input box is framed by a rounded border (hint row above it), the cursor shifted into it.
func TestBoxFrame(t *testing.T) {
	for _, w := range []int{200, 100} {
		m := New(Config{})
		m.attach(&bytes.Buffer{}, w)
		m.box.Insert("short")
		lines, row, col := m.boxLines()
		n := len(lines)
		if n < 4 || !strings.Contains(strip(lines[1]), "╭─") || !strings.HasSuffix(strip(lines[1]), "╮") ||
			!strings.Contains(strip(lines[n-1]), "╰─") || !strings.HasSuffix(strip(lines[n-1]), "╯") {
			t.Fatalf("%d cols: no frame: %q", w, lines)
		}
		for _, l := range lines[2 : n-1] {
			if s := strip(l); !strings.Contains(s, "│ ") || !strings.HasSuffix(s, " │") || width.String(s) != width.String(lines[1]) {
				t.Errorf("%d cols: a side row is not framed to equal width: %q", w, s)
			}
		}
		if s := strip(lines[row]); row != 3 || !strings.Contains(s, "short") || col != width.String(s[:strings.Index(s, "short")])+5 {
			t.Errorf("%d cols: cursor row %d col %d not after the text in %q", w, row, col, s)
		}
	}
}

// the box has no background colour, and 2 spaces and a blank row of padding inside its frame.
func TestBoxNoBgPadded(t *testing.T) {
	m := New(Config{})
	m.attach(&bytes.Buffer{}, 100)
	m.box.Insert("short")
	lines, row, col := m.boxLines()
	if len(lines) != 6 {
		t.Fatalf("want hint, top, blank, text, blank, bottom: got %d rows: %q", len(lines), lines)
	}
	for _, l := range lines {
		if strings.Contains(l, "[48;") {
			t.Errorf("background escape in %q", l)
		}
	}
	for _, i := range []int{2, 4} {
		if s := strip(lines[i]); strings.Trim(s, "│ ") != "" || width.String(s) != width.String(strip(lines[1])) {
			t.Errorf("row %d is not a blank padding row: %q", i, s)
		}
	}
	if s := strip(lines[3]); !strings.HasPrefix(s, "│  ") || !strings.HasSuffix(s, "  │") || !strings.Contains(s, "│  "+strip(m.box.Prompt)+"short") {
		t.Errorf("text row lacks 2 spaces each side: %q", s)
	}
	if s := strip(lines[row]); row != 3 || col != width.String(s[:strings.Index(s, "short")])+5 {
		t.Errorf("cursor row %d col %d is not after the text in %q", row, col, s)
	}
}
