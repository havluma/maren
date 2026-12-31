package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// a long state line is cut at ~300 chars in the rows the sea mirror sends.
func TestListStateIsCapped(t *testing.T) {
	home := t.TempDir()
	t.Setenv("MAREN_HOME", home)
	t.Setenv("OWEN_HOME", home)
	dir := filepath.Join(vesselsDir(), "wick")
	if err := os.MkdirAll(filepath.Join(dir, "run"), 0o755); err != nil {
		t.Fatal(err)
	}
	toml := "[vessel]\nname = \"wick\"\nkind = \"deckhand\"\npurpose = \"a test vessel\"\n"
	_ = os.WriteFile(filepath.Join(dir, "vessel.toml"), []byte(toml), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "run", "state"), []byte("2026-11-26T17:00:00Z made: "+strings.Repeat("long ", 400)+"\n"), 0o644)
	for _, r := range vesselRows() {
		if r.Name == "wick" {
			if n := len([]rune(r.State)); n != 300 || !strings.HasSuffix(r.State, "…") {
				t.Errorf("state is %d runes: %.40q", n, r.State)
			}
			return
		}
	}
	t.Fatal("wick missing")
}
