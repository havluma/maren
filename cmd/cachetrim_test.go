package cmd

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/havluma/maren/internal/config"
)

// TestTrimMarenFiles: on a temp home, old archived runs and ended deckhands
// go; fresh ones, live ones, keepers, their children, the names in
// tide_never_trim and the harbor stay.
func TestTrimMarenFiles(t *testing.T) {
	neverTrim(t, `tide_never_trim = ["webapp", "shop"]`)
	home := t.TempDir()
	now := time.Now()
	old := now.Add(-2 * time.Hour)
	day := now.Add(-25 * time.Hour)
	mk := func(rel, body string, at time.Time) {
		p := filepath.Join(home, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		for d := p; d != home; d = filepath.Dir(d) {
			_ = os.Chtimes(d, at, at)
		}
	}
	deck := "[vessel]\nname = \"x\"\nkind = \"deckhand\"\n"
	keeper := "[vessel]\nkind = \"keeper\"\n"
	mk("archive/run-old/a.txt", "x", day)
	mk("archive/run-new/a.txt", "x", old)
	mk("archive/vessels/deck-old-2026/a.txt", "x", day)
	mk("archive/vessels/deck-new-2026/a.txt", "x", old)
	mk("archive/vessels/webapp.kid-2026/a.txt", "x", day)
	mk("archive/vessels/deck-old-2026/b.txt", "x", day)
	_ = os.Chtimes(filepath.Join(home, "archive/vessels"), now, now) // fresh container
	mk("vessels/ended/work/repo/.git/objects/ab", "x", old)
	_ = os.Chmod(filepath.Join(home, "vessels/ended/work/repo/.git/objects/ab"), 0o444)
	mk("vessels/ended/vessel.toml", deck, old)
	mk("vessels/ended/run/turn.log", "x", old)
	mk("vessels/fresh/vessel.toml", deck, now)
	mk("vessels/live/vessel.toml", deck, old)
	mk("vessels/live/run/live.lock", strconv.Itoa(os.Getpid()), old)
	_ = os.Chtimes(filepath.Join(home, "vessels/live/run/live.lock"), now, now) // its owner (this process) wrote it
	mk("vessels/stale/vessel.toml", deck, old)
	mk("vessels/stale/run/live.lock", "999999999", old) // its owner died: no lock
	mk("vessels/webapp/vessel.toml", keeper, old)
	mk("vessels/webapp/trees/a/x", "x", old)
	mk("vessels/shop/vessel.toml", deck, old) // a keeper by name, whatever it says
	mk("vessels/webapp.child/vessel.toml", deck, old)
	mk("vessels/harbor/vessel.toml", deck, old)
	mk("vessels/nokind/PURPOSE.md", "x", old)

	removed, freed := trimMarenFiles(home, now)
	slices.Sort(removed)
	if want := []string{"archive/run-old", "archive/vessels/deck-old-2026", "vessels/ended", "vessels/stale"}; !slices.Equal(removed, want) {
		t.Fatalf("removed %v, want %v", removed, want)
	}
	if freed <= 0 {
		t.Errorf("freed %d", freed)
	}
	for _, gone := range []string{"archive/run-old", "archive/vessels/deck-old-2026", "vessels/ended", "vessels/stale"} {
		if _, err := os.Stat(filepath.Join(home, gone)); !os.IsNotExist(err) {
			t.Errorf("%s still there (%v)", gone, err)
		}
	}
	for _, kept := range []string{"archive/run-new", "archive/vessels/deck-new-2026", "archive/vessels/webapp.kid-2026", "vessels/fresh", "vessels/live", "vessels/webapp/trees/a",
		"vessels/shop", "vessels/webapp.child", "vessels/harbor", "vessels/nokind"} {
		if _, err := os.Stat(filepath.Join(home, kept)); err != nil {
			t.Errorf("%s: %v", kept, err)
		}
	}
}

// neverTrim writes the global config with the given lines.
func neverTrim(t *testing.T, lines string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(config.GlobalPath()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config.GlobalPath(), []byte(lines+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Without tide_never_trim only the harbor is kept by name: an ended deckhand
// named shop goes, the harbor stays; with it, shop stays too.
func TestTrimNeverConfiguredOrNot(t *testing.T) {
	now := time.Now()
	old := now.Add(-2 * time.Hour)
	for _, c := range []struct {
		config string
		want   []string
	}{
		{"", []string{"vessels/shop"}},
		{`tide_never_trim = ["shop"]`, nil},
	} {
		neverTrim(t, c.config)
		home := t.TempDir()
		for _, n := range []string{"shop", "harbor"} {
			p := filepath.Join(home, "vessels", n, "vessel.toml")
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte("[vessel]\nkind = \"deckhand\"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			_ = os.Chtimes(p, old, old)
			_ = os.Chtimes(filepath.Dir(p), old, old)
		}
		if removed, _ := trimMarenFiles(home, now); !slices.Equal(removed, c.want) {
			t.Errorf("config %q: removed %v, want %v", c.config, removed, c.want)
		}
	}
}

func TestEndedDeckhand(t *testing.T) {
	now := time.Now()
	old := now.Add(-25 * time.Hour)
	for _, c := range []struct {
		name  string
		dir   string   // folder name
		files []string // entries; a trailing / is a directory
		at    time.Time
		want  bool
	}{
		{"old chore.toml", "canary-6", []string{"chore.toml", "run/", "work/", "guide.md"}, old, true},
		{"old work only", "ears-2", []string{"work/"}, old, true},
		{"fresh chore.toml", "base1039", []string{"chore.toml", "work/"}, now, false},
		{"work only 2h", "fltshots", []string{"work/"}, now.Add(-2 * time.Hour), false},
		{"only notes.txt", "click4", []string{"notes.txt"}, old, false},
		{"work and notes", "click5", []string{"work/", "notes.txt"}, old, false},
		{"kind vessel", "kept1", []string{"vessel.toml"}, old, false},
		{"harbor", "harbor", []string{"chore.toml"}, old, false},
	} {
		dir := filepath.Join(t.TempDir(), c.dir)
		var paths []string
		for _, f := range c.files {
			p := filepath.Join(dir, f)
			if strings.HasSuffix(f, "/") {
				if err := os.MkdirAll(p, 0o755); err != nil {
					t.Fatal(err)
				}
			} else {
				body := "x"
				if f == "vessel.toml" {
					body = "[vessel]\nkind = \"vessel\"\n"
				}
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			paths = append(paths, p)
		}
		for _, p := range append(paths, dir) {
			if err := os.Chtimes(p, c.at, c.at); err != nil {
				t.Fatal(err)
			}
		}
		if got := endedDeckhand(dir, c.dir, map[string]bool{"harbor": true}, now); got != c.want {
			t.Errorf("%s: endedDeckhand = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestCacheTrimWhy(t *testing.T) {
	now := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	day := now.Add(-25 * time.Hour)
	for _, c := range []struct {
		name   string
		last   time.Time
		tide   bool
		chores int
		want   string
	}{
		{"first time, calm", time.Time{}, false, 0, ""},
		{"a day ago, calm", day, false, 0, ""},
		{"an hour ago", now.Add(-time.Hour), false, 0, "looked at lately"},
		{"tide builds", day, true, 0, "a tide builds"},
		{"chore runs", day, false, 1, "a chore runs"},
	} {
		if got := cacheTrimWhy(c.last, now, c.tide, c.chores); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
