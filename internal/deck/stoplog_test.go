package deck

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// A tide's stop leaves a line in Config.ReflowLog: what the region held before it was wiped.
func TestStopLogsPanel(t *testing.T) {
	file := filepath.Join(t.TempDir(), "deck-reflow.log")
	m := New(Config{ReflowLog: file})
	m.attach(io.Discard, 100)
	m.h = 30
	m.restart = true
	t.Cleanup(func() { _ = os.Unsetenv(resumedEnv) })
	m.stop()
	b, _ := os.ReadFile(file)
	if !regexp.MustCompile(`(?m)^\S+ \S+ stop panel=\d+ h=30 w=100 pend=0 late=0$`).Match(b) {
		t.Errorf("no stop line in %q", b)
	}
}
