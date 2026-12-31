package deck

import (
	"io"
	"strings"
	"testing"

	"github.com/havluma/carrier/width"
)

// A markdown table is drawn as a table: borders, bold header, cells wrapped inside the columns at the width.
func TestTableDrawsBordersAndWraps(t *testing.T) {
	m := New(Config{})
	m.attach(io.Discard, 40)
	m.say(spHarbor, part{Text: "before\n| name | what | n |\n|---|---|--:|\n| a | a long cell that has to wrap inside its column | 1 |\n| bb | short | 22 |\nafter"})
	rows := m.pane.Window(1000)
	var all []string
	for _, r := range rows {
		s := strip(r)
		all = append(all, s)
		t.Log(s)
		if n := width.String(s); n > 40 {
			t.Errorf("row of %d columns: %q", n, s)
		}
	}
	got := strings.Join(all, "\n")
	for _, want := range []string{"┌", "┬", "┐", "├", "┼", "┤", "└", "┴", "┘", "│ name", "before", "after"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "|---") || strings.Count(got, "wrap")+strings.Count(got, "column") != 2 {
		t.Errorf("separator left or cell cut:\n%s", got)
	}
	if n := strings.Count(got, "│      │ to wrap"); n < 1 {
		t.Errorf("cell did not wrap onto rows (%d):\n%s", n, got)
	}
}
