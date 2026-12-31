package deck

import (
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/havluma/carrier/term"
	"github.com/havluma/carrier/width"
)

// A block's head row has a background over the text column, and follows the width when the stream is made again.
func TestHeadRowBackgroundFillsTheRow(t *testing.T) {
	m := accentModel(100)
	for _, w := range []int{100, 60, 180} {
		m.r.W = w
		m.restream()
		heads := 0
		for _, r := range m.pane.Window(1000) {
			if !strings.Contains(r, "\x1b[48;5;") {
				continue
			}
			heads++
			if _, pad := m.colR(); width.String(r) != len(pad)+min(w, colW) { // the margin is plain, the band the column's
				t.Errorf("width %d: head row of %d columns: %q", w, width.String(r), strip(r))
			}
		}
		if heads != 1 {
			t.Errorf("width %d: %d rows with a background, want 1", w, heads)
		}
	}
}

// F3 flips the column between the middle column and the whole width, and the choice is kept.
func TestF3TogglesColumnWidth(t *testing.T) {
	file := filepath.Join(t.TempDir(), "view")
	colWidth := func(m *Model) (int, string) { r, pad := m.colR(); return r.W, pad }
	m := New(Config{ViewFile: file})
	m.attach(io.Discard, 200)
	if w, pad := colWidth(m); w != colW || pad == "" {
		t.Fatalf("column %d, margin %q: want the middle column", w, pad)
	}
	m.onEvent(term.F(3, 0))
	if w, pad := colWidth(m); w != 200 || pad != "" {
		t.Errorf("after F3: column %d, margin %q, want 200 and none", w, pad)
	}
	if !strings.Contains(m.box.KeysHint, "F3 width") {
		t.Errorf("hint %q has no F3 width", m.box.KeysHint)
	}
	again := New(Config{ViewFile: file})
	again.attach(io.Discard, 200)
	if w, _ := colWidth(again); w != 200 {
		t.Errorf("full width not kept in the view file: column %d", w)
	}
	m.onEvent(term.F(3, 0))
	if w, _ := colWidth(m); w != colW {
		t.Errorf("after F3 twice: column %d, want %d", w, colW)
	}
}
