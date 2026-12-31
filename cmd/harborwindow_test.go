package cmd

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/havluma/carrier/msg"
)

// A voice line longer than any scanner buffer (17 MB) is read, and so are the lines after it.
func TestReadFollowLongLine(t *testing.T) {
	long := `2026-11-25T15:54:46+01:00 [words from harbor · turn · re: 7] "` + strings.Repeat("x", 17<<20) + `"`
	short := `2026-11-25T15:54:46+01:00 [tell from harbor → captain · re: 7] "done"`
	var ids []string
	last := readFollow(strings.NewReader("10 "+long+"\n20 "+short+"\n"), "5", func(id string, _ msg.Voice) { ids = append(ids, id) })
	if last != "20" || len(ids) != 2 {
		t.Fatalf("last %q, ids %v; want both lines", last, ids)
	}
}

// A console that starts (fresh or after a tide) asks for the last messages; one that follows
// on after a broken follow asks only for what is after its last id (no doubles).
func TestHarborFollowArgsStart(t *testing.T) {
	if a := strings.Join(harborFollowArgs("d", "")[2:], " "); a != "--last 40" {
		t.Fatalf("start: %q, want --last 40", a)
	}
	if a := strings.Join(harborFollowArgs("d", "20")[2:], " "); a != "--after 20" {
		t.Fatalf("follow on: %q, want --after 20", a)
	}
}

// The one setting harbor in config.toml says where the harbor lives: unset, <home>/harbor; a
// folder, that folder; "<friend>:<path>", the vessel commands run there through ssh.
func TestHarborPlaceSetting(t *testing.T) {
	home := t.TempDir()
	t.Setenv("MAREN_HOME", home)
	if f, d := harborPlace(); f != "" || d != filepath.Join(home, "harbor") {
		t.Fatalf("unset: %q %q", f, d)
	}
	side := filepath.Join(home, "side-harbor")
	write := func(s string) {
		if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("harbor = " + strconv.Quote(filepath.ToSlash(side)) + "\n")
	if f, d := harborPlace(); f != "" || d != side {
		t.Fatalf("a folder: %q %q, want %q", f, d, side)
	}
	write("harbor = \"vant:/home/user/.maren/harbor\"\n")
	_ = os.WriteFile(filepath.Join(home, "hosts.toml"), []byte("[hosts.vant]\ntype = \"ssh\"\ntarget = \"vant\"\n"), 0o644)
	if f, d := harborPlace(); f != "vant" || d != "/home/user/.maren/harbor" {
		t.Fatalf("a friend: %q %q", f, d)
	}
	c, err := harborVessel(context.Background(), "", "up", harborDir())
	if err != nil {
		t.Fatal(err)
	}
	if a := strings.Join(c.Args, " "); !strings.Contains(a, " vant ") || !strings.Contains(a, "vessel up /home/user/.maren/harbor") {
		t.Fatalf("on vant: %q", a)
	}
}

// A line of a harbor of harbors_also is shown under its name, its ids its own (never the harbor's).
func TestAlsoVoiceIsItsOwn(t *testing.T) {
	v := msg.Voice{Message: msg.Message{Kind: msg.Tell, From: "harbor", To: "captain", About: "turn · re: 0, 3"}}
	x := alsoVoice(alsoName("vant:/home/user/.maren/harbor-vant"), "9", v)
	if x.Vessel != "harbor·vant" || x.ID != "harbor·vant/9" || x.Line.From != "harbor·vant" || x.Line.About != "turn · re: harbor·vant/0,harbor·vant/3" {
		t.Fatalf("%+v", x)
	}
}
