package proc

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"
)

func TestSame(t *testing.T) {
	pid := os.Getpid()
	start := StartTime(pid)
	if runtime.GOOS == "windows" && start.IsZero() {
		t.Fatal("no start time for own process")
	}
	if !Same(pid, start) || !Same(pid, time.Time{}) {
		t.Fatal("own process not recognised")
	}
	if !start.IsZero() && Same(pid, start.Add(-time.Hour)) {
		t.Fatal("a different start time must not match (reused pid)")
	}
	if Same(999999, time.Time{}) {
		t.Fatal("dead pid alive")
	}
}

// A lock written before its pid's process was born belongs to a process
// that ended: the pid was reused.
func TestAliveSinceReusedPid(t *testing.T) {
	pid := os.Getpid()
	start := StartTime(pid)
	if start.IsZero() {
		t.Skip("no start time here")
	}
	lock := filepath.Join(t.TempDir(), "live.lock")
	if err := os.WriteFile(lock, []byte(strconv.Itoa(pid)), 0o644); err != nil {
		t.Fatal(err)
	}
	old := start.Add(-time.Hour)
	if err := os.Chtimes(lock, old, old); err != nil {
		t.Fatal(err)
	}
	st, _ := os.Stat(lock)
	if AliveSince(pid, st.ModTime()) {
		t.Fatal("a lock older than the process counts as its own (reused pid)")
	}
	now := time.Now()
	_ = os.Chtimes(lock, now, now)
	st, _ = os.Stat(lock)
	if !AliveSince(pid, st.ModTime()) {
		t.Fatal("own fresh lock not alive")
	}
	if AliveSince(999999, now) {
		t.Fatal("dead pid alive")
	}
}

func TestNamed(t *testing.T) {
	pids, err := Named("no-such-program-at-all")
	if err != nil || len(pids) != 0 {
		t.Fatalf("Named = %v, %v", pids, err)
	}
}
