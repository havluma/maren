package hosts

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestQuote(t *testing.T) {
	cases := map[string]string{
		"list":        "list",
		"api/feat":    "api/feat",
		"hello there": "'hello there'",
		"it's":        `'it'\''s'`,
		"":            "''",
		"a&b":         "'a&b'",
	}
	for in, want := range cases {
		if got := Quote(in); got != want {
			t.Errorf("Quote(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestSplitRef(t *testing.T) {
	hs := map[string]*Host{"wsl": {}}
	if h, r, ok := SplitRef("wsl:api/feat", hs); !ok || h != "wsl" || r != "api/feat" {
		t.Errorf("SplitRef wsl = %v %v %v", h, r, ok)
	}
	for _, s := range []string{"C:/dev/x", "box:feat", "feat", "wsl:"} {
		if _, _, ok := SplitRef(s, hs); ok {
			t.Errorf("SplitRef(%q) should not match", s)
		}
	}
	if ValidName("c") == nil {
		t.Error("single letter host names must be rejected (drive letters)")
	}
}

func TestDistros(t *testing.T) {
	utf16le := func(s string) []byte {
		var b []byte
		for _, r := range s {
			b = append(b, byte(r), 0)
		}
		return b
	}
	got := parseDistros(utf16le("Ubuntu\r\ndocker-desktop\r\n\r\n"))
	if len(got) != 2 || got[0] != "Ubuntu" || got[1] != "docker-desktop" {
		t.Errorf("parse: %q", got)
	}
	if CleanDistro("Ubuntu (Default)") != "Ubuntu" || CleanDistro("* Ubuntu-22.04") != "Ubuntu-22.04" {
		t.Error("clean")
	}
}

// A host installs from the repo's releases (havluma/maren): the archive
// maren_<version>_<os>_<arch>, and the binary becomes ~/.local/bin/maren.
func TestInstallScriptDownloadsFromTheRepo(t *testing.T) {
	s := InstallScript("v1.2.3")
	for _, want := range []string{
		"https://github.com/havluma/maren/releases/download/v1.2.3/maren_1.2.3_${os}_${a}.tar.gz",
		"~/.local/bin/maren",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("install script lacks %s:\n%s", want, s)
		}
	}
}

// The friends file says the era's name in its header, not maren (#59).
func TestSaveHeaderSaysEraName(t *testing.T) {
	h := t.TempDir()
	t.Setenv("MAREN_HOME", h)
	if err := Save(map[string]*Host{"pc": {Name: "pc"}}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(h, "hosts.toml"))
	if first := strings.SplitN(string(b), "\n", 2)[0]; !strings.Contains(first, "'maren friend add/rm'") {
		t.Fatalf("header: %q", first)
	}
	if hs, err := Load(); err != nil || hs["pc"] == nil {
		t.Fatalf("load: %v %v", hs, err)
	}
}
