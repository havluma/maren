package cmd

import (
	"bytes"
	"regexp"
	"strings"
	"testing"
)

// ansiRe matches ANSI colour/style escape sequences (look always colours its samples).
var ansiRe = regexp.MustCompile("\x1b\\[[0-9;]*m")

// maren look prints every kind of message, as A and as B, its kind in words.
func TestLookPrintsEveryKind(t *testing.T) {
	t.Setenv("MAREN_HOME", t.TempDir())
	var buf bytes.Buffer
	rootCmd.SetOut(&buf)
	defer rootCmd.SetOut(nil)
	rootCmd.SetArgs([]string{"look"})
	defer rootCmd.SetArgs(nil)
	if err := rootCmd.Execute(); err != nil {
		t.Fatal(err)
	}
	out := ansiRe.ReplaceAllString(buf.String(), "")
	for _, label := range []string{"› said", "answer", "talk", "draft", "? ", "question", "news", "made", "event",
		"harbor·laptop → captain", "harbor·vant → harbor·laptop", "keeper → harbor·laptop", "B · draft"} {
		if !strings.Contains(out, label) {
			t.Errorf("no %q in:\n%s", label, out)
		}
	}
}
