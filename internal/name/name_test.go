package name

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func home(t *testing.T) string {
	t.Helper()
	h := t.TempDir()
	t.Setenv("MAREN_HOME", h)
	Forget()
	t.Cleanup(Forget)
	return h
}

func TestStoryBeforeAnyDive(t *testing.T) {
	home(t)
	s := Story()
	if len(s) != 3 || s[0].Name != "oven" || s[0].When != "meant" || s[1].Name != "owen" || s[2].Name != "maren" || s[2].When != "2026-10-31" {
		t.Fatalf("story: %+v", s)
	}
	if Current() != "maren" { // a fresh install says maren (#26)
		t.Fatalf("current: %s", Current())
	}
}

func TestDiveAppendsNeverRewrites(t *testing.T) {
	home(t)
	day := time.Date(2026, 5, 14, 0, 0, 0, 0, time.UTC)
	prev, err := Dive("kraken", "it grew arms", day)
	if err != nil || prev != "maren" {
		t.Fatalf("dive: %q %v", prev, err)
	}
	before, _ := os.ReadFile(Path())
	if !strings.Contains(string(before), "- oven (meant):") || !strings.Contains(string(before), "- maren (2026-10-31): from mare, the sea") || !strings.Contains(string(before), "- kraken (2026-05-14): it grew arms") {
		t.Fatalf("names.md:\n%s", before)
	}
	if Current() != "kraken" {
		t.Fatalf("current after dive: %s", Current())
	}
	// Someone wrote a line of their own: it stays, as does everything else.
	f, _ := os.OpenFile(Path(), os.O_APPEND|os.O_WRONLY, 0o644)
	_, _ = f.WriteString("a note of Ada's\n")
	f.Close()
	before, _ = os.ReadFile(Path())
	if _, err := Dive("tide", "", day.AddDate(0, 1, 0)); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(Path())
	if !strings.HasPrefix(string(after), string(before)) {
		t.Fatalf("the story was rewritten:\n%s\n---\n%s", before, after)
	}
	names := []string{}
	for _, e := range Story() {
		names = append(names, e.Name)
	}
	if strings.Join(names, ",") != "oven,owen,maren,kraken,tide" {
		t.Fatalf("eras: %v", names)
	}
	if _, err := Dive("tide", "", day); err == nil {
		t.Error("dove into the era it is already in")
	}
	for _, bad := range []string{"", "Two Words", "x/y", "-a"} {
		if _, err := Dive(bad, "", day); err == nil {
			t.Errorf("dove as %q", bad)
		}
	}
}

func TestConfigNameWins(t *testing.T) {
	h := home(t)
	_ = os.WriteFile(filepath.Join(h, "config.toml"), []byte("name = \"selkie\"\n"), 0o644)
	if Current() != "selkie" {
		t.Fatalf("current: %s", Current())
	}
}

func TestCeremonyOnce(t *testing.T) {
	home(t)
	if c := Ceremony(); c != "" {
		t.Fatalf("first start has no ceremony: %q", c)
	}
	if _, err := Dive("kraken", "it grew arms", time.Now()); err != nil {
		t.Fatal(err)
	}
	c := Ceremony()
	if !strings.Contains(c, "dove as maren, came up as kraken") || !strings.Contains(c, "it grew arms") {
		t.Fatalf("ceremony: %q", c)
	}
	if c := Ceremony(); c != "" {
		t.Fatalf("said twice: %q", c)
	}
}

func TestCeremonyAfterDiveWithoutConsole(t *testing.T) {
	home(t) // never announced anything: a dive still gets its ceremony
	if _, err := Dive("kraken", "", time.Now()); err != nil {
		t.Fatal(err)
	}
	if c := Ceremony(); !strings.Contains(c, "dove as maren, came up as kraken") {
		t.Fatalf("ceremony: %q", c)
	}
}

func TestLately(t *testing.T) {
	home(t)
	// The built-in story's last era (maren) is lately for two weeks too.
	if l := Lately(time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)); !strings.Contains(l, "as owen") || !strings.Contains(l, "maren") {
		t.Errorf("lately after the built-in maren era: %q", l)
	}
	now := time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC)
	if Lately(now) != "" {
		t.Error("lately without a recent dive")
	}
	_, _ = Dive("kraken", "it grew arms", now)
	if l := Lately(now); !strings.Contains(l, "maren") || !strings.Contains(l, "kraken") {
		t.Errorf("lately: %q", l)
	}
	if Lately(now.AddDate(0, 1, 0)) != "" {
		t.Error("still lately a month later")
	}
}

func TestSay(t *testing.T) {
	cases := map[string]string{
		"maren manages sessions":                     "kraken manages sessions",
		"Maren began. Type maren help.":              "Kraken began. Type kraken help.",
		"the maren console (maren ui)":               "the kraken console (kraken ui)",
		"maren's files (~/.maren) stay":              "kraken's files (~/.maren) stay",
		"~/.maren/config.toml":                       "~/.maren/config.toml",
		"maren.exe and sea@maren.local":              "maren.exe and sea@maren.local",
		"github.com/havluma/maren and maren/x-1":     "github.com/havluma/maren and maren/x-1",
		"MAREN_HOME, maren-guide.md, marens, $maren": "MAREN_HOME, maren-guide.md, marens, $maren",
		"<repo>/.maren/config.toml":                  "<repo>/.maren/config.toml",
		"ends with maren.":                           "ends with kraken.",
		`the "maren" repo`:                           `the "maren" repo`,
	}
	for in, want := range cases {
		if got := sayAs(in, "kraken"); got != want {
			t.Errorf("sayAs(%q) = %q, want %q", in, got, want)
		}
	}
	if got := sayAs("maren help", "maren"); got != "maren help" {
		t.Errorf("as maren: %q", got)
	}
}

func TestArticle(t *testing.T) {
	if Article("otter") != "an otter" || Article("kraken") != "a kraken" {
		t.Error(Article("otter"), Article("kraken"))
	}
}

// A names.md someone started by hand (no eras, no last line end) is added
// to, not replaced, and the story so far comes before the new era.
func TestDiveIntoAHandWrittenStory(t *testing.T) {
	home(t)
	_ = os.MkdirAll(filepath.Dir(Path()), 0o755)
	_ = os.WriteFile(Path(), []byte("# my names\nsome words"), 0o644)
	if _, err := Dive("kraken", "", time.Now()); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(Path())
	if !strings.HasPrefix(string(b), "# my names\nsome words\n- oven (meant)") {
		t.Fatalf("names.md:\n%s", b)
	}
	names := []string{}
	for _, e := range Story() {
		names = append(names, e.Name)
	}
	if strings.Join(names, ",") != "oven,owen,maren,kraken" {
		t.Fatalf("eras: %v", names)
	}
}

// A name from config or a hand-edited story never brings control
// characters into a terminal title.
func TestCurrentIsClean(t *testing.T) {
	home(t) // (config.toml cannot hold control characters: TOML refuses them)
	_ = os.MkdirAll(filepath.Dir(Path()), 0o755)
	_ = os.WriteFile(Path(), []byte("- sel\x1b]0;x\x07kie (2026-01-01): hand-edited\n"), 0o644)
	if n := Current(); n != "sel]0;xkie" {
		t.Fatalf("current: %q", n)
	}
	if n := clean(strings.Repeat("a", 50)); len(n) != 32 {
		t.Errorf("long name kept: %d", len(n))
	}
}

// SayFormat says the fixed text in the name, and a % in a name from the
// config stays a %, not a verb.
func TestSayFormat(t *testing.T) {
	h := home(t)
	if got := fmt.Sprintf(SayFormat("maren: %s (see: maren list)"), "maren"); got != "maren: maren (see: maren list)" {
		t.Errorf("fresh home: %q", got)
	}
	_ = os.WriteFile(filepath.Join(h, "config.toml"), []byte("name = \"50%d\"\n"), 0o644)
	Forget()
	if got := fmt.Sprintf(SayFormat("maren has %d session(s)"), 3); got != "50%d has 3 session(s)" {
		t.Errorf("a %% in the name: %q", got)
	}
}

// Session branches lead with the era's name; earlier eras' names are still
// known, newest first, so branches are recognised (#59).
func TestBranchPrefixes(t *testing.T) {
	h := home(t)
	if p, e := BranchPrefix(), EarlierBranchPrefixes(); p != "maren" || strings.Join(e, ",") != "owen" {
		t.Fatalf("fresh: %s %v", p, e)
	}
	if _, err := Dive("kraken", "", time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	Forget()
	if p, e := BranchPrefix(), EarlierBranchPrefixes(); p != "kraken" || strings.Join(e, ",") != "maren,owen" {
		t.Fatalf("after a dive: %s %v", p, e)
	}
	_ = os.WriteFile(filepath.Join(h, "config.toml"), []byte("name = \"Two Words\"\n"), 0o644)
	Forget()
	if p := BranchPrefix(); p != Binary {
		t.Fatalf("a name that cannot lead a branch: %s", p)
	}
}
