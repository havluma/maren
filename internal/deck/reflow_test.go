package deck

import (
	"io"
	"strings"
	"testing"

	"github.com/havluma/carrier/width"
)

// What was said is kept as text, not as rows: when the terminal gets narrower
// every row of the stream (old and new) fits it, nothing is lost, and when it
// grows again the rows are the same as at first.
func TestStreamWrapsAgainOnResize(t *testing.T) {
	m := New(Config{})
	m.attach(io.Discard, 100)
	long := strings.TrimSpace(strings.Repeat("a long sentence that goes on and on without end ", 8))
	m.say(spPerson, part{Text: long})
	m.print(func(r renderer) []string { return r.More(spPerson, part{Text: "- " + long}) })
	m.print(foldRows("Ada", []LiveItem{{Key: "k", Name: "a deckhand with a rather long name for the row", OK: true, Result: "ok"}}))
	m.say(spHarbor, part{Text: "short", Style: "1"})

	words := func(rows []string) string {
		var out []string
		for _, r := range rows {
			out = append(out, strings.Fields(strings.TrimLeft(strip(r), "▌ "))...)
		}
		return strings.Join(out, " ")
	}
	first := append([]string(nil), m.pane.Window(1000)...)
	text100 := words(first)

	for _, w := range []int{60, 100} {
		m.r.W = w
		m.restream()
		rows := m.pane.Window(1000)
		for _, r := range rows {
			if n := width.String(strip(r)); n > w {
				t.Errorf("width %d: row of %d columns: %q", w, n, strip(r))
			}
		}
		if w == 60 && len(rows) <= len(first) {
			t.Errorf("width 60: %d rows, want more than %d", len(rows), len(first))
		}
		if got := words(rows); got != text100 {
			t.Errorf("width %d: text changed:\n%s\n%s", w, got, text100)
		}
	}
	if got := m.pane.Window(1000); strings.Join(got, "\n") != strings.Join(first, "\n") {
		t.Errorf("back at 100 the rows are not the same as at first")
	}
}
