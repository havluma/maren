package proc

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestEditPathList(t *testing.T) {
	sep := string(os.PathListSeparator)
	old, nw := filepath.Join("x", "dev", "maren"), filepath.Join("x", "Programs", "maren")
	list := strings.Join([]string{"a", old + string(filepath.Separator), "b", old + "-old"}, sep)
	got, said := EditPathList(list, sep, old, nw, nil)
	if want := strings.Join([]string{"a", "b", old + "-old", nw}, sep); got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if !strings.Contains(said, "took") || !strings.Contains(said, "put") {
		t.Fatal(said)
	}
	if again, said := EditPathList(got, sep, old, nw, nil); again != got || said != "" {
		t.Fatalf("twice: %q %q", again, said)
	}
	expanded, _ := EditPathList("%X%"+sep+"c", sep, old, nw, func(s string) string { return strings.ReplaceAll(s, "%X%", old) })
	if expanded != "c"+sep+nw {
		t.Fatalf("expanded: %q", expanded)
	}
}

func TestSwapPathEnv(t *testing.T) {
	sep := string(os.PathListSeparator)
	env := SwapPathEnv([]string{"A=1", "PATH=" + strings.Join([]string{"p", "old", "new"}, sep)}, "old", "new")
	if env[0] != "A=1" || env[1] != "PATH="+strings.Join([]string{"new", "p"}, sep) {
		t.Fatalf("%v", env)
	}
}

func TestFixUserPathFile(t *testing.T) {
	f := filepath.Join(t.TempDir(), "path")
	sep := string(os.PathListSeparator)
	_ = os.WriteFile(f, []byte("a"+sep+"old\n"), 0o644)
	t.Setenv(UserPathFileEnv, f)
	said, undo, err := FixUserPath("old", "new")
	if err != nil || said == "" {
		t.Fatal(said, err)
	}
	if b, _ := os.ReadFile(f); strings.TrimSpace(string(b)) != "a"+sep+"new" {
		t.Fatalf("%q", b)
	}
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(f); string(b) != "a"+sep+"old\n" {
		t.Fatalf("undo: %q", b)
	}
}

func TestInsideAndExe(t *testing.T) {
	sep := string(filepath.Separator)
	if !Inside("a"+sep+"b"+sep+"c", "a"+sep+"b") || Inside("a"+sep+"bc", "a"+sep+"b") || !Inside("a"+sep+"b", "a"+sep+"b") {
		t.Fatal("Inside")
	}
	self, _ := os.Executable()
	c := exec.Command(self, "-test.run=^$")
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	defer c.Wait()
	got := Exe(c.Process.Pid)
	if got == "" {
		t.Skip("no program path for a process here")
	}
	a, _ := filepath.EvalSymlinks(got)
	b, _ := filepath.EvalSymlinks(self)
	if !strings.EqualFold(a, b) {
		t.Fatalf("Exe: %s, want %s", got, self)
	}
}
