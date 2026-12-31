package cmd

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// The console shows only what is written to doing.log after it started, whole lines, in order.
func TestDoingTailNewLinesOnly(t *testing.T) {
	p := filepath.Join(t.TempDir(), "doing.log")
	at := time.Now().Format(time.RFC3339)
	add := func(s string) {
		f, _ := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		_, _ = f.WriteString(s)
		_ = f.Close()
	}
	add("2020-01-01T00:00:00Z\told command\n")
	tail := newDoingTail(p)
	if got := tail.next(); got != nil {
		t.Fatalf("old line shown: %v", got)
	}
	add(at + "\tone\n" + at + "\ttwo\n" + at + "\tthr")
	if got := tail.next(); !reflect.DeepEqual(got, []string{"one", "two"}) {
		t.Fatalf("got %v", got)
	}
	add("ee\n")
	if got := tail.next(); !reflect.DeepEqual(got, []string{"three"}) {
		t.Fatalf("got %v", got)
	}
}

// A command the vessel wrote quoted (it has lines) comes back as its own lines, whole.
func TestDoingTailQuotedCommand(t *testing.T) {
	p := filepath.Join(t.TempDir(), "doing.log")
	tail := newDoingTail(p)
	line := time.Now().Format(time.RFC3339) + "\t" + `"echo hi\necho second"` + "\n"
	if err := os.WriteFile(p, []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := tail.next(); !reflect.DeepEqual(got, []string{"echo hi\necho second"}) {
		t.Fatalf("got %q", got)
	}
}
