package deck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/havluma/carrier/stream"
)

// style-3: what needs the captain is pinned under the box, one amber ⚑ row each, at most 3 and a count.
func TestStyle3NeedsRow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "needs.md")
	f := &NeedsFile{Path: path}
	amber := sgr("38", stream.Palette[spDeckhand].Dark) // the amber of what runs now
	rows := func(text string) []string {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		m := New(Config{})
		m.attach(&buffer{}, 100)
		m.takeLive(Sea{Needs: f.Read()})
		var out []string
		_, below := m.above() // the needs are pinned under the box
		for _, l := range below {
			if strings.Contains(l, "⚑") {
				if !strings.Contains(l, amber) {
					t.Errorf("not amber: %q", l)
				}
				out = append(out, strings.TrimSpace(strip(l)))
			}
		}
		return out
	}
	got := rows("# the harbor's needs\nsign the PR #12\n\nanswer Wick about the tide\n")
	if len(got) != 2 || got[0] != "⚑ needs you · sign the PR #12" || got[1] != "⚑ needs you · answer Wick about the tide" {
		t.Errorf("2 lines: %q", got)
	}
	if got := rows(""); len(got) != 0 {
		t.Errorf("empty: %q", got)
	}
	if got := rows("a\nb\nc\nd\ne\n"); len(got) != 5 || got[2] != "⚑ needs you · c" || got[4] != "⚑ needs you · e" { // every need its own row, none counted away (the captain 4 Dec 09:16)
		t.Errorf("5 lines: %q", got)
	}
	if got := rows(strings.Repeat("x", 300)); len(got) != 1 || strings.Contains(got[0], "…") || len([]rune(got[0])) > 100 {
		t.Errorf("long line not wrapped (first row): %q", got)
	}
	os.Remove(path)
	if got := f.Read(); got != nil {
		t.Errorf("no file: %q", got)
	}
}
