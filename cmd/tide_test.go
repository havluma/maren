package cmd

import (
	"errors"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
)

// A new maren that does not start is tried a few times, then the old one is
// put back as it was and the error says why.
func TestSwapInBrokenMarenPutsTheOldOneBack(t *testing.T) {
	noPause(t)
	t.Setenv("MAREN_HOME", filepath.Join(t.TempDir(), "home"))
	dir := t.TempDir()
	cur := filepath.Join(dir, exeName("maren"))
	next := filepath.Join(dir, exeName("maren-next"))
	if err := os.WriteFile(cur, []byte("the old maren"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(next, []byte("not a program"), 0o755); err != nil {
		t.Fatal(err)
	}
	err := swapIn(cur, next)
	if err == nil || !strings.Contains(err.Error(), "the new maren did not start (") {
		t.Fatalf("swapIn of a broken maren: %v, want an error that says why", err)
	}
	if b, _ := os.ReadFile(cur); string(b) != "the old maren" {
		t.Errorf("the old maren is not back: %q", b)
	}
	if olds, _ := filepath.Glob(cur + ".old*"); len(olds) != 0 {
		t.Errorf("left behind: %v", olds)
	}
}

// A rollback that fails is said, not hidden behind "the old one is back"
// (5 Dec: two landings, the second's rollback failed silently).
func TestSwapInFailedRollbackIsSaid(t *testing.T) {
	t.Setenv("MAREN_HOME", filepath.Join(t.TempDir(), "home"))
	dir := t.TempDir()
	cur := filepath.Join(dir, exeName("maren"))
	next := filepath.Join(dir, exeName("maren-next"))
	if err := os.WriteFile(cur, []byte("the old maren"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(next, []byte("not a program"), 0o755); err != nil {
		t.Fatal(err)
	}
	was := startsUpCheck
	t.Cleanup(func() { startsUpCheck = was })
	startsUpCheck = func(string) error {
		olds, _ := filepath.Glob(cur + ".old*")
		for _, o := range olds {
			_ = os.Remove(o) // another landing took the aside file
		}
		return errors.New("exit status 0xc0000142")
	}
	err := swapIn(cur, next)
	if err == nil || strings.Contains(err.Error(), "the old one is back") || !strings.Contains(err.Error(), "could NOT be put back") {
		t.Fatalf("swapIn with a failed rollback: %v, want an error that says the old maren is not back", err)
	}
}

func TestStartsUpMissingProgram(t *testing.T) {
	noPause(t)
	if err := startsUp(filepath.Join(t.TempDir(), exeName("nothing"))); err == nil {
		t.Fatal("a missing program counts as started")
	}
}

func noPause(t *testing.T) {
	was := startsUpPause
	startsUpPause = 0
	t.Cleanup(func() { startsUpPause = was })
}

// The tide stamps the version into the module the source declares, so a
// running maren can build a source whose module path moved.
func TestVersionLDFlagsFollowsTheSourcesModule(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("// moved\nmodule github.com/havluma/maren\n\ngo 1.24.2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, want := versionLDFlags(dir, "v1.2.3"), "-X github.com/havluma/maren/cmd.version=v1.2.3"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	// Windows line endings, a quoted path and a trailing comment.
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module \"example.com/x\" // c\r\ngo 1.24\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := sourceModule(dir); got != "example.com/x" {
		t.Errorf("quoted module: got %q", got)
	}
	// No go.mod: this binary's own module (the one this test is built in).
	bi, _ := debug.ReadBuildInfo()
	if got := sourceModule(t.TempDir()); bi == nil || got != bi.Main.Path || !strings.HasPrefix(got, "github.com/havluma/") {
		t.Errorf("fallback module %q", got)
	}
}

// A previous binary comes back under the name it was moved aside from.
func TestTakenFrom(t *testing.T) {
	d := t.TempDir()
	for old, want := range map[string]string{
		"maren.exe.old-20260101-120000": "maren.exe",
		"maren.exe.old-20261031-154738": "maren.exe",
		"maren.exe.old":                 "maren.exe",
		"maren.old-20260101-120000":     "maren",
		"something":                     "something",
	} {
		if got := takenFrom(filepath.Join(d, old)); got != filepath.Join(d, want) {
			t.Errorf("takenFrom(%s) = %s, want %s", old, filepath.Base(got), want)
		}
	}
}

func fileText(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("%s: %v", filepath.Base(p), err)
	}
	return string(b)
}

// After a tide, rollback puts the previous maren back under the name it was
// taken from and keeps the newer one aside.
func TestRollbackPutsThePreviousBack(t *testing.T) {
	t.Setenv("MAREN_HOME", filepath.Join(t.TempDir(), "home"))
	dir := t.TempDir()
	_ = os.MkdirAll(tideDir(), 0o755)
	cur := filepath.Join(dir, exeName("maren"))
	_ = os.WriteFile(cur, []byte("new"), 0o755)
	prev := filepath.Join(dir, exeName("maren")+".old-20260101-120000")
	_ = os.WriteFile(prev, []byte("previous"), 0o755)
	_ = os.WriteFile(filepath.Join(tideDir(), "previous"), []byte(prev+"\n"), 0o644)
	if err := rollbackAt(cur); err != nil {
		t.Fatal(err)
	}
	if got := fileText(t, cur); got != "previous" {
		t.Errorf("maren is %q", got)
	}
	if got := fileText(t, cur+".rolledback"); got != "new" {
		t.Errorf("the newer maren was not kept aside: %q", got)
	}
}

func TestTideNoticeLines(t *testing.T) {
	got := tideNoticeLines("v1.2.3-4-gabc\nv1.2.3-2-gdef\n- first change\n- second change\n")
	want := []string{"🌱 maren v1.2.3-4-gabc is in", "  - first change", "  - second change"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("notice = %q, want %q", got, want)
	}
	if tideNoticeLines("") != nil {
		t.Error("an empty note says nothing")
	}
}
