package portable

import (
	"path/filepath"
	"testing"
)

// The files the program kept off the remote are lost with the machine; the
// stripped secret lines are set up again. Their names only, never a value.
func TestRebuildStayedAndSecrets(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "harbor", "home", "rebuild")
	write(t, filepath.Join(dir, "stayed.txt"), "sea/idea.md\tlooks like customer data (a personnummer)\r\n\r\n")
	write(t, filepath.Join(dir, "secrets.txt"), "config.toml: github_token\n")
	r := check(t, home)
	want(t, r, Lost, "file", "sea/idea.md: only here")
	want(t, r, Again, "secret", "config.toml: github_token")
}
