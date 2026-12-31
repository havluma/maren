package cmd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHomeCheck(t *testing.T) {
	t.Setenv("VESSEL_HOME", t.TempDir()) // an empty older vessel home
	home := t.TempDir()
	var b bytes.Buffer
	if n, err := homeCheck(&b, home, false, false); n != 0 || err != nil || !strings.Contains(b.String(), "nothing would be lost") {
		t.Fatalf("empty home: %d %v %q", n, err, b.String())
	}

	if err := os.WriteFile(filepath.Join(home, "notes.toml"), []byte("[[notes]]\nid = 1\ntext = \"call the customer\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "hosts.toml"), []byte("[hosts.pc2]\ntoken = \"s3cret\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rebuild := filepath.Join(home, "harbor", "home", "rebuild")
	if err := os.MkdirAll(rebuild, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rebuild, "secrets.txt"), []byte("hosts.toml: hosts.pc2.token"), 0o644); err != nil {
		t.Fatal(err)
	}
	b.Reset()
	if n, err := homeCheck(&b, home, false, false); n != 2 || err != nil {
		t.Fatalf("lost: %d %v %q", n, err, b.String())
	}
	o := b.String()
	for _, s := range []string{"would be lost if this machine died now (2):", "notes and reminders: only here", "set up again on a new machine (1):", "hosts.toml: hosts.pc2.token: stripped", "friends: pc2"} {
		if !strings.Contains(o, s) {
			t.Fatalf("missing %q in:\n%s", s, o)
		}
	}
	if strings.Contains(o, "s3cret") || strings.Contains(o, "call the customer") {
		t.Fatalf("a file's content is printed:\n%s", o)
	}

	b.Reset()
	var r struct {
		Findings []struct{ Level string } `json:"findings"`
	}
	if n, err := homeCheck(&b, home, false, true); n != 2 || err != nil || json.Unmarshal(b.Bytes(), &r) != nil || len(r.Findings) == 0 {
		t.Fatalf("--json: %d %v %q", n, err, b.String())
	}

	if _, err := homeCheck(&b, filepath.Join(home, "none"), false, false); err == nil || !strings.Contains(err.Error(), "no home") {
		t.Fatalf("missing home: %v", err)
	}
}

func TestHomeBootstrap(t *testing.T) {
	t.Setenv("VESSEL_HOME", t.TempDir())
	home := t.TempDir()
	var b bytes.Buffer
	if err := homeBootstrap(&b, home, false, false); err == nil || !strings.Contains(err.Error(), "--dry-run") {
		t.Fatalf("without --dry-run: %v", err)
	}
	if err := homeBootstrap(&b, home, true, false); err != nil || !strings.Contains(b.String(), "dry run") || !strings.Contains(b.String(), "gh auth login") {
		t.Fatalf("dry run: %v %q", err, b.String())
	}
}
