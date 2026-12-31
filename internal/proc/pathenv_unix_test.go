//go:build !windows

package proc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFixUserPathRcFiles(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv(UserPathFileEnv, "")
	t.Setenv("PATH", "/usr/bin")
	old := filepath.Join(home, "dev", "maren")
	inst := filepath.Join(home, ".local", "bin")
	bashrc := "alias x=y\nexport PATH=\"$HOME/dev/maren:$PATH\"\nexport PATH=\"$HOME/dev/maren-old:$PATH\"\n"
	_ = os.WriteFile(filepath.Join(home, ".bashrc"), []byte(bashrc), 0o644)
	said, undo, err := FixUserPath(old, inst)
	if err != nil || said == "" {
		t.Fatal(said, err)
	}
	b, _ := os.ReadFile(filepath.Join(home, ".bashrc"))
	if !strings.Contains(string(b), "export PATH=\""+inst+":$PATH\"") || !strings.Contains(string(b), "$HOME/dev/maren-old") {
		t.Fatalf(".bashrc:\n%s", b)
	}
	if _, err := os.Stat(filepath.Join(home, ".profile")); err == nil {
		t.Fatal(".profile written although .bashrc names the new folder")
	}
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(home, ".bashrc")); string(b) != bashrc {
		t.Fatalf("undo:\n%s", b)
	}

	// nothing names either folder: ~/.profile gets a line
	_ = os.Remove(filepath.Join(home, ".bashrc"))
	if _, undo, err = FixUserPath(old, inst); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(home, ".profile")); !strings.Contains(string(b), `$HOME/.local/bin:$PATH`) {
		t.Fatalf(".profile:\n%s", b)
	}
	_ = undo()
	if _, err := os.Stat(filepath.Join(home, ".profile")); err == nil {
		t.Fatal("undo left .profile")
	}
}
