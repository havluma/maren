package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// list --json prints the rows plain list prints (the sea mirror reads it).
func TestListJSONHoldsVessels(t *testing.T) {
	home := t.TempDir()
	t.Setenv("MAREN_HOME", home)
	t.Setenv("OWEN_HOME", home)
	dir := filepath.Join(vesselsDir(), "wick")
	if err := os.MkdirAll(filepath.Join(dir, "run"), 0o755); err != nil {
		t.Fatal(err)
	}
	toml := "[vessel]\nname = \"wick\"\nkind = \"deckhand\"\npurpose = \"a test vessel\"\n"
	if err := os.WriteFile(filepath.Join(dir, "vessel.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "run", "state"), []byte("2026-11-26T17:00:00Z made: all done\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := captureStdout(t, func() {
		if err := listJSON(""); err != nil {
			t.Fatal(err)
		}
	})
	var rows []struct{ Name, State, At string }
	if err := json.Unmarshal([]byte(out), &rows); err != nil {
		t.Fatalf("not JSON: %v\n%s", err, out)
	}
	for _, r := range rows {
		if r.Name == "wick" && r.State == "made: all done" && r.At != "" {
			return
		}
	}
	t.Fatalf("wick with its state missing: %s", out)
}
