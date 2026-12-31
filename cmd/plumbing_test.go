package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// --file reads long text from a file or standard input, after the words.
func TestTextFromFile(t *testing.T) {
	f := filepath.Join(t.TempDir(), "msg.md")
	long := "Use `jq '.x'` and \"quotes\"\r\nsecond line\n"
	if err := os.WriteFile(f, []byte(long), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := textFrom(nil, f); err != nil || got != "Use `jq '.x'` and \"quotes\"\nsecond line" {
		t.Errorf("file: %q %v", got, err)
	}
	if got, _ := textFrom([]string{"note:"}, f); !strings.HasPrefix(got, "note:\n\nUse") {
		t.Errorf("words and file: %q", got)
	}
	old := textStdin
	defer func() { textStdin = old }()
	textStdin = strings.NewReader("from stdin\n")
	if got, err := textFrom(nil, "-"); err != nil || got != "from stdin" {
		t.Errorf("stdin: %q %v", got, err)
	}
	textStdin = strings.NewReader("  ")
	if _, err := textFrom(nil, "-"); err == nil {
		t.Error("empty stdin accepted")
	}
	if _, err := textFrom(nil, filepath.Join(t.TempDir(), "none")); err == nil {
		t.Error("a missing file accepted")
	}
	if got, _ := textFrom([]string{"a", "b"}, ""); got != "a b" {
		t.Errorf("words: %q", got)
	}
}
