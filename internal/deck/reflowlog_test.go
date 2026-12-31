package deck

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/havluma/carrier/term"
)

// Every full redraw leaves a line in Config.ReflowLog, and every resize event too (no reflow).
func TestReflowLogsLine(t *testing.T) {
	file := filepath.Join(t.TempDir(), "logs", "deck-reflow.log")
	m := New(Config{ReflowLog: file})
	m.attach(io.Discard, 100)
	m.h = 30
	m.onEvent(term.Event{Type: term.ResizeEvent, W: 90, H: 28})
	m.onEvent(term.Event{Type: term.ResizeEvent, W: 80, H: 24})
	m.redrawView()
	b, _ := os.ReadFile(file)
	got := string(b)
	for _, want := range []string{
		`resize w=90 h=28 no reflow`, `resize w=80 h=24 no reflow`,
		`reflow cause=view old=100x30 new=80x24 rows=`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
	if !regexp.MustCompile(`(?m)^\d{4}-\d\d-\d\d \d\d:\d\d:\d\d\.\d{3} reflow cause=view .* ms=\d+\.\d\dms$`).MatchString(got) {
		t.Errorf("no well-formed reflow line: %q", got)
	}
}
