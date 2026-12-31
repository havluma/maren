package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// mainWith is a repo on main and a branch "work" (two commits: a.txt, b.txt)
// from it; run runs git, write writes a file and commits it.
func mainWith(t *testing.T) (repo string, run func(args ...string) string, write func(file, content, msg string)) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	repo = t.TempDir()
	run = func(args ...string) string {
		t.Helper()
		c := exec.Command("git", append([]string{"-c", "user.email=t@t", "-c", "user.name=t"}, args...)...)
		c.Dir = repo
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write = func(file, content, msg string) {
		t.Helper()
		_ = os.WriteFile(filepath.Join(repo, file), []byte(content), 0o644)
		run("add", file)
		run("commit", "-q", "-m", msg)
	}
	run("init", "-q", "-b", "main")
	write("base.txt", "base\n", "init")
	run("checkout", "-q", "-b", "work")
	write("a.txt", "a\n", "a")
	write("b.txt", "b\n", "b")
	run("checkout", "-q", "main")
	write("other.txt", "other\n", "main moves on")
	return repo, run, write
}
