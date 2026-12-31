package config

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
)

// fakeUser gives the test a user home of its own, without MAREN_HOME.
func fakeUser(t *testing.T) string {
	t.Helper()
	uh := t.TempDir()
	if r, err := filepath.EvalSymlinks(uh); err == nil {
		uh = r // long names, not 8.3 (Windows)
	}
	t.Setenv("USERPROFILE", uh)
	t.Setenv("HOME", uh)
	t.Setenv(HomeEnvVar, "")
	return uh
}

func gitT(t *testing.T, dir string, args ...string) string {
	t.Helper()
	c := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
	out, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func writeT(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func tomlT(t *testing.T, p string, v any) {
	t.Helper()
	var b strings.Builder
	if err := toml.NewEncoder(&b).Encode(v); err != nil {
		t.Fatal(err)
	}
	writeT(t, p, b.String())
}

func readT(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestHomeEnvAndDefault(t *testing.T) {
	uh := fakeUser(t)
	if got := Home(); got != filepath.Join(uh, ".maren") {
		t.Fatalf("default: %s", got)
	}
	t.Setenv(HomeEnvVar, "/m")
	if Home() != "/m" {
		t.Fatal("MAREN_HOME")
	}
	env := WithHome([]string{"A=1", "maren_home=/y"}, "/z")
	if strings.Join(env, " ") != "A=1 MAREN_HOME=/z" {
		t.Fatalf("WithHome: %v", env)
	}
}

func TestRewriteToml(t *testing.T) {
	sep := string(filepath.Separator)
	from, to := filepath.Join("H", "old"), filepath.Join("H", "new")
	pairs := [][2]string{{from, to}, {"~/old", "~/new"}}
	in := "repo_root = 'X'\n" +
		"worktree = '" + from + sep + "worktrees" + sep + "a'\n" +
		"dir = \"" + strings.ReplaceAll(from+sep+"b", `\`, `\`) + "\"\n" +
		"x = '" + filepath.ToSlash(from) + "/harbor'\nkeep = '" + from + "-old'\nroot = '~/old'\n"
	got := rewriteToml(in, pairs)
	want := "repo_root = 'X'\n" +
		"worktree = '" + to + sep + "worktrees" + sep + "a'\n" +
		"dir = \"" + strings.ReplaceAll(to+sep+"b", `\`, `\`) + "\"\n" +
		"x = '" + filepath.ToSlash(to) + "/harbor'\nkeep = '" + from + "-old'\nroot = '~/new'\n"
	if got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
	if s := replaceBounded("see ~/old; ~/old. ~/olds ~/old.bak", "~/old", "~/new", false); s != "see ~/new; ~/new. ~/olds ~/old.bak" {
		t.Fatal(s)
	}
}
