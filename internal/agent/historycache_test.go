package agent

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func walks() int {
	histMu.Lock()
	defer histMu.Unlock()
	return histWalks
}

// old sets a file or folder's time back, as if written long ago.
func old(t *testing.T, p string, ago time.Duration) {
	t.Helper()
	at := time.Now().Add(-ago)
	if err := os.Chtimes(p, at, at); err != nil {
		t.Fatal(err)
	}
}

func TestHistoryFileCache(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "jobs")
	_ = os.MkdirAll(sub, 0o755)
	for _, n := range []string{"a.json", "b.json"} {
		_ = os.WriteFile(filepath.Join(sub, n), nil, 0o644)
	}
	conv := filepath.Join(dir, "x-id.jsonl")
	_ = os.WriteFile(conv, []byte("{}\n"), 0o644)
	old(t, conv, time.Hour)
	old(t, sub, time.Hour)
	old(t, dir, time.Hour)

	if got := historyFile(dir, "id"); got != conv {
		t.Fatalf("first: %q, want %q", got, conv)
	}
	n := walks()
	if got := historyFile(dir, "id"); got != conv || walks() != n {
		t.Fatalf("second: %q after %d walks, want %q from the cache", got, walks()-n, conv)
	}

	// a newer conversation in a folder that held none: not looked at, found
	// by the next full walk
	newer := filepath.Join(sub, "y-id.jsonl")
	_ = os.WriteFile(newer, []byte("{}\n"), 0o644)
	old(t, newer, 30*time.Minute) // older than the write below, on any clock
	if got := historyFile(dir, "id"); got != conv || walks() != n {
		t.Fatalf("a new file in another folder: %q (%d walks), want %q from the cache", got, walks()-n, conv)
	}
	old(t, sub, time.Hour) // settled
	full := histFull
	histFull = 0
	got := historyFile(dir, "id")
	histFull = full
	if got != newer || walks() != n+1 {
		t.Fatalf("full walk: %q (%d walks), want %q", got, walks()-n, newer)
	}
	_ = historyFile(dir, "id")
	n = walks()

	// the older one written to again: the newest without a walk
	_ = os.WriteFile(conv, []byte("{}\n{}\n"), 0o644)
	if got := historyFile(dir, "id"); got != conv || walks() != n {
		t.Fatalf("after a write: %q (%d walks), want %q from the cache", got, walks()-n, conv)
	}

	// the kept file gone, even with its folder's time unchanged (a coarse
	// clock): walked again, the other found
	was, _ := os.Stat(dir)
	_ = os.Remove(conv)
	if err := os.Chtimes(dir, was.ModTime(), was.ModTime()); err != nil {
		t.Fatal(err)
	}
	if got := historyFile(dir, "id"); got != newer || walks() != n+1 {
		t.Fatalf("after removing: %q (%d walks), want %q walked again", got, walks()-n, newer)
	}

	// no folder: nothing, and nothing kept
	if got := historyFile(filepath.Join(dir, "none"), "id"); got != "" {
		t.Fatalf("no folder: %q", got)
	}
}

// A new conversation beside the kept one (or in the agent folder) is seen
// at once: those folders are looked at.
func TestHistoryFileSeesNewBeside(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "s")
	_ = os.MkdirAll(sub, 0o755)
	conv := filepath.Join(sub, "a-id.jsonl")
	_ = os.WriteFile(conv, []byte("{}\n"), 0o644)
	old(t, conv, time.Hour)
	old(t, sub, time.Hour)
	old(t, dir, time.Hour)
	if got := historyFile(dir, "id"); got != conv {
		t.Fatalf("first: %q", got)
	}
	beside := filepath.Join(sub, "b-id.jsonl")
	_ = os.WriteFile(beside, []byte("{}\n"), 0o644)
	old(t, beside, 30*time.Minute) // older than the next one, on any clock
	if got := historyFile(dir, "id"); got != beside {
		t.Fatalf("beside: %q, want %q", got, beside)
	}
	old(t, sub, time.Hour)
	top := filepath.Join(dir, "c-id.jsonl")
	_ = os.WriteFile(top, []byte("{}\n"), 0o644)
	if got := historyFile(dir, "id"); got != top {
		t.Fatalf("in the agent folder: %q, want %q", got, top)
	}
}
