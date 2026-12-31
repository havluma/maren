package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func withHome(t *testing.T) string {
	t.Helper()
	h := t.TempDir()
	t.Setenv("MAREN_HOME", h)
	return h
}

func TestSetGlobalCreatesFile(t *testing.T) {
	h := withHome(t)
	v, err := SetGlobal("console_height", "FULL")
	if err != nil || v != "full" {
		t.Fatalf("SetGlobal = %q, %v", v, err)
	}
	b, _ := os.ReadFile(filepath.Join(h, "config.toml"))
	text := string(b)
	if !strings.Contains(text, "# maren global configuration.") {
		t.Error("new file should start from the commented template")
	}
	// placed right after the commented example
	if !strings.Contains(text, "# console_height = \"60%\"\nconsole_height = \"full\"\n") {
		t.Errorf("console_height not after its example:\n%s", text)
	}
	g, err := LoadGlobal()
	if err != nil || g.ConsoleHeight != "full" {
		t.Fatalf("LoadGlobal = %q, %v", g.ConsoleHeight, err)
	}
}

func TestSetGlobalKeepsCommentsAndKeys(t *testing.T) {
	h := withHome(t)
	in := "# mine\r\ntheme = \"light\" # keep\r\nconsole_height = \"half\"\r\n\r\n[agents.pi]\r\ncommand = \"pi\"\r\nconsole_height = \"not top level\"\r\n"
	path := filepath.Join(h, "config.toml")
	os.WriteFile(path, []byte(in), 0o644)
	if _, err := SetGlobal("console_height", "80"); err != nil {
		t.Fatal(err)
	}
	if _, err := SetGlobal("editor", `a "b"`); err != nil {
		t.Fatal(err)
	}
	if _, err := SetGlobal("sea", "no"); err == nil {
		t.Error("sea = no should fail")
	}
	if _, err := SetGlobal("sea", "false"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	want := "# mine\r\ntheme = \"light\" # keep\r\nconsole_height = \"80%\"\r\neditor = \"a \\\"b\\\"\"\r\nsea = false\r\n\r\n[agents.pi]\r\ncommand = \"pi\"\r\nconsole_height = \"not top level\"\r\n"
	if string(b) != want {
		t.Errorf("got\n%q\nwant\n%q", b, want)
	}
	if v, set, _ := GlobalValue("console_height"); !set || v != "80%" {
		t.Errorf("console_height = %q, %v", v, set)
	}
}

func TestSetGlobalRejects(t *testing.T) {
	withHome(t)
	for _, c := range [][2]string{
		{"console_height", "10%"},
		{"theme", "blue"},
		{"nope", "x"},
		{"agents", "x"},
		{"shell", "sh"},
	} {
		if _, err := SetGlobal(c[0], c[1]); err == nil {
			t.Errorf("SetGlobal(%q, %q) should fail", c[0], c[1])
		}
	}
	if _, err := os.Stat(GlobalPath()); err == nil {
		t.Error("a failed set should not create the file")
	}
}

func TestSetTopLevelNoTrailingNewlineOrEmpty(t *testing.T) {
	if got := setTopLevel("", "theme", `theme = "dark"`); got != "theme = \"dark\"\n" {
		t.Errorf("empty: %q", got)
	}
	if got := setTopLevel("a = 1\n[t]\nb = 2\n", "theme", `theme = "dark"`); got != "a = 1\ntheme = \"dark\"\n\n[t]\nb = 2\n" {
		t.Errorf("before table: %q", got)
	}
}

func TestSetGlobalRefusesUnsafeEdits(t *testing.T) {
	h := withHome(t)
	path := filepath.Join(h, "config.toml")
	// a multi-line string whose text looks like the key: editing it would
	// change the string, so nothing is written
	in := "note = \"\"\"\nconsole_height = \"x\"\n\"\"\"\n"
	os.WriteFile(path, []byte(in), 0o644)
	if _, err := SetGlobal("console_height", "full"); err == nil {
		t.Error("an edit that changes another value should fail")
	}
	if b, _ := os.ReadFile(path); string(b) != in {
		t.Errorf("file changed:\n%s", b)
	}
	// a file that does not parse is reported as such and left alone
	os.WriteFile(path, []byte("theme = \n"), 0o644)
	if _, err := SetGlobal("theme", "light"); err == nil || !strings.Contains(err.Error(), "reading") {
		t.Errorf("broken file: %v", err)
	}
	if b, _ := os.ReadFile(path); string(b) != "theme = \n" {
		t.Errorf("broken file changed:\n%s", b)
	}
}

func TestSetGlobalKeepsMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes are not kept on Windows")
	}
	h := withHome(t)
	path := filepath.Join(h, "config.toml")
	os.WriteFile(path, []byte("theme = \"dark\"\n"), 0o640)
	if _, err := SetGlobal("theme", "light"); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(path); st.Mode().Perm() != 0o640 {
		t.Errorf("mode %v, want 0640", st.Mode().Perm())
	}
}

// console_width (#102): a number of columns or full; nonsense is refused.
func TestSetConsoleWidth(t *testing.T) {
	withHome(t)
	if v, err := SetGlobal("console_width", " 120 "); err != nil || v != "120" {
		t.Fatalf("SetGlobal 120 = %q, %v", v, err)
	}
	g, err := LoadGlobal()
	if n, _ := ParseConsoleWidth(g.ConsoleWidth); err != nil || n != 120 {
		t.Fatalf("console_width = %q (%d), %v", g.ConsoleWidth, n, err)
	}
	if v, err := SetGlobal("console_width", "FULL"); err != nil || v != "full" {
		t.Fatalf("SetGlobal full = %q, %v", v, err)
	}
	for _, bad := range []string{"10", "wide", "-5"} {
		if _, err := SetGlobal("console_width", bad); err == nil {
			t.Errorf("console_width %q accepted", bad)
		}
	}
	if n, err := ParseConsoleWidth(""); err != nil || n != 0 {
		t.Errorf("unset = %d, %v; want 0 (the whole width)", n, err)
	}
}
