package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/havluma/maren/internal/config"
)

// Tab completes vessel names too: the folders under vessels/, once each.
func TestDeckNamesIncludeVessels(t *testing.T) {
	t.Setenv("MAREN_HOME", t.TempDir())
	v := config.VesselsDir()
	for _, d := range []string{"backend", "backend.mailkit-5", ".hidden"} {
		if err := os.MkdirAll(filepath.Join(v, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(v, "note.txt"), nil, 0o644)
	got := map[string]int{}
	for _, n := range deckNames() {
		got[n]++
	}
	if got["backend"] != 1 || got["backend.mailkit-5"] != 1 || got["note.txt"] != 0 || got[".hidden"] != 0 {
		t.Fatalf("names = %v", got)
	}
}
