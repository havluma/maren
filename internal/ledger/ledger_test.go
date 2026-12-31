package ledger

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Merge adds only the lines this copy lacks; lines from both machines are
// there after it, each once.
func TestMerge(t *testing.T) {
	ours, theirs := Path(t.TempDir()), Path(t.TempDir())
	a := `{"id":"a","ref":"r/a","question":"Q?","answer":"A"}`
	b := `{"id":"b","ref":"r/b","question":"Q2?","answer":"B"}`
	o := `{"id":"a2","of":"a","outcome":"landed"}`
	_ = os.WriteFile(ours, []byte(a+"\n"), 0o644)
	_ = os.WriteFile(theirs, []byte(a+"\n"+o+"\nnot json\n"+b+"\n"), 0o644)
	if n, err := Merge(ours, theirs); err != nil || n != 2 {
		t.Fatalf("merged %d %v", n, err)
	}
	if n, _ := Merge(ours, theirs); n != 0 {
		t.Fatalf("merged %d again", n)
	}
	if n, err := Merge(ours, filepath.Join(t.TempDir(), "none")); err != nil || n != 0 {
		t.Fatalf("no copy: %d %v", n, err)
	}
	got, _ := os.ReadFile(ours)
	if string(got) != a+"\n"+o+"\n"+b+"\n" {
		t.Fatalf("%q", got)
	}
	if strings.Contains(string(got), "not json") {
		t.Fatal("a line that is no JSON was merged")
	}
}
