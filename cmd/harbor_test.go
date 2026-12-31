package cmd

import (
	"os"
	"path/filepath"
	"testing"
)

// The live harbor's turn is busy (the console's status bar); a harbor that waits is not. A
// turn no longer holds the tide (the console after goes on by line id).
func TestHarborBusyOnlyInTurn(t *testing.T) {
	t.Setenv("MAREN_HOME", t.TempDir())
	run := filepath.Join(harborDir(), "run")
	if err := os.MkdirAll(run, 0o755); err != nil {
		t.Fatal(err)
	}
	for state, want := range map[string]string{
		"2026-11-25T15:00:00+01:00 waits":       "",
		"2026-11-25T15:00:00+01:00 turn: hello": "the harbor works",
		"2026-11-25T15:00:00+01:00 said: re: 7": "",
	} {
		if err := os.WriteFile(filepath.Join(run, "state"), []byte(state+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		harborBusyMu.Lock()
		harborBusyAt = harborBusyAt.AddDate(-1, 0, 0) // drop the shared answer
		harborBusyMu.Unlock()
		if got := harborBusy(); got != (want != "") {
			t.Fatalf("state %q: harborBusy = %v, want %q", state, got, want)
		}
	}
}

// A fresh home gets its harbor (a new machine): ensureHarbor makes its folder
// and finds it again the next time.
func TestEnsureHarborFreshHome(t *testing.T) {
	t.Setenv("MAREN_HOME", t.TempDir())
	if err := ensureHarbor(); err != nil {
		t.Fatal(err)
	}
	if !exists(filepath.Join(harborDir(), "vessel.toml")) || !exists(filepath.Join(harborDir(), "memory.md")) {
		t.Fatal("not the harbor")
	}
	if err := ensureHarbor(); err != nil {
		t.Fatal(err)
	}
}
