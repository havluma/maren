package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A voice.log over 1 MB is cut to its last ~256 KB, whole lines only.
func TestTrimVoiceLog(t *testing.T) {
	p := filepath.Join(t.TempDir(), "voice.log")
	line := strings.Repeat("x", 99) + "\n"
	if err := os.WriteFile(p, []byte(strings.Repeat(line, 12000)), 0o644); err != nil { // 1.2 MB
		t.Fatal(err)
	}
	trimVoiceLog(p)
	b, _ := os.ReadFile(p)
	if len(b) > voiceLogKeep || len(b) < voiceLogKeep-200 || len(b)%100 != 0 {
		t.Fatalf("kept %d bytes", len(b))
	}
	trimVoiceLog(p) // under the limit: untouched
	if b2, _ := os.ReadFile(p); len(b2) != len(b) {
		t.Fatal("small file was cut")
	}
}
