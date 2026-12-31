package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A maren swapped in on disk by another process (no tide/ready left) after
// this console started: the console starts again as it, with no swap (3 Dec).
func TestDeckRestartsForDiskSwap(t *testing.T) {
	t.Setenv("MAREN_HOME", t.TempDir())
	exe, err := runningExe()
	if err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(exe)
	if err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(exe, later, later); err != nil {
		t.Skip("cannot touch the test binary:", err)
	}
	t.Cleanup(func() { _ = os.Chtimes(exe, st.ModTime(), st.ModTime()) })
	if err := deckApplyTide(); err != nil {
		t.Fatalf("console does not start again as the maren on disk: %v", err)
	}
	b, _ := os.ReadFile(filepath.Join(os.Getenv("MAREN_HOME"), "console.log"))
	if !strings.Contains(string(b), "tide: maren on disk is") {
		t.Fatalf("console.log = %q", b)
	}
}
