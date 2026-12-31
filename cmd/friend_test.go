package cmd

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/havluma/maren/internal/hosts"
)

func TestOlderMaren(t *testing.T) {
	for _, c := range []struct {
		theirs, ours string
		older        bool
	}{
		{"v0.4.0", "v0.5.0", true},
		{"v0.5.0", "v0.5.0-3-gabc1234", true},
		{"v0.5.0-2-gdef5678", "v0.5.0-3-gabc1234", true},
		{"v0.5.0-3-gabc1234", "v0.5.0-3-gabc1234", false},
		{"v0.5.0-4-g1234567", "v0.5.0-3-gabc1234", false}, // newer: never brought back
		{"v0.10.0", "v0.9.9", false},
		{"dev-abc1234", "v0.5.0", false}, // a dev build: no guessing
		{"", "v0.5.0", false},
	} {
		if got := olderMaren(c.theirs, c.ours); got != c.older {
			t.Errorf("olderMaren(%q, %q) = %v", c.theirs, c.ours, got)
		}
	}
	if versionRev("v0.5.0-3-gabc1234") != "abc1234" || versionRev("v0.5.0") != "v0.5.0" || versionRev("v0.5.0-dirty") != "" || versionRev("dev") != "" {
		t.Error("versionRev")
	}
}

// friendWorld is a home with two friends over ssh and fakes for the look,
// the catch-up and the wash (no ssh, no builds). The looks run in
// goroutines of their own (one per friend), so the fakes share it under mu.
type friendWorld struct {
	mu       sync.Mutex
	looks    map[string]string // friend -> probe output ("" = no answer)
	later    map[string]string // friend -> what later looks see (a tide came meanwhile)
	probes   map[string]int
	caughtUp []string
}

func newFriendWorld(t *testing.T) *friendWorld {
	home := t.TempDir()
	t.Setenv("MAREN_HOME", home)
	toml := "[hosts.box]\ntype = \"ssh\"\ntarget = \"user@10.0.0.2\"\n[hosts.vant]\ntype = \"ssh\"\ntarget = \"vant\"\n"
	if err := os.WriteFile(filepath.Join(home, "hosts.toml"), []byte(toml), 0o600); err != nil {
		t.Fatal(err)
	}
	w := &friendWorld{looks: map[string]string{}, later: map[string]string{}, probes: map[string]int{}}
	oldRun, oldCatch, oldVer := runOnFriend, catchUpFriend, version
	t.Cleanup(func() { runOnFriend, catchUpFriend, version = oldRun, oldCatch, oldVer })
	version = "v0.5.0-3-gabc1234"
	runOnFriend = func(h *hosts.Host, script string, d time.Duration) (string, string, error) {
		w.mu.Lock()
		defer w.mu.Unlock()
		out := w.looks[h.Name]
		if w.later[h.Name] != "" && w.probes[h.Name] > 0 {
			out = w.later[h.Name]
		}
		w.probes[h.Name]++
		if out == "" {
			return "", "ssh: connect to host vant port 22: Connection timed out", errors.New("exit status 255")
		}
		return out, "", nil
	}
	catchUpFriend = func(h *hosts.Host, ver string) error {
		w.mu.Lock()
		defer w.mu.Unlock()
		w.caughtUp = append(w.caughtUp, h.Name+"@"+ver)
		w.looks[h.Name] = strings.Replace(w.looks[h.Name], "version=maren version v0.4.0", "version=maren version "+ver, 1)
		return nil
	}
	return w
}

// sees sets what a friend's looks see (later: from the second look on).
func (w *friendWorld) sees(name, now, later string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.looks[name] = now
	if later != "" {
		w.later[name] = later
	}
}

func look(ver string, diskGB, load float64) string {
	return "version=maren version " + ver + "\ndisk=" + strconv.Itoa(int(diskGB*1024*1024)) +
		"\nload=" + strconv.FormatFloat(load, 'f', 2, 64) + "\ncpus=4\nprobe=ok\n"
}

func deedsOf(name string) string {
	f := hosts.LoadCare()[name]
	if f == nil {
		return ""
	}
	var s []string
	for _, d := range f.Deeds {
		s = append(s, d.Text)
	}
	return strings.Join(s, " | ")
}

// A friend that was away (vant) is silent in the console; when it comes
// back with an old maren it catches up by itself. A friend low on disk (box) gets no heavy work, and the
// console says so gently.
func TestFriendsAreCaredFor(t *testing.T) {
	w := newFriendWorld(t)
	// vant was last seen three days ago
	_ = hosts.SaveCare(map[string]*hosts.Friend{"vant": {Health: hosts.Health{Version: "v0.4.0", LastSeen: time.Now().Add(-72 * time.Hour)}}})
	w.sees("box", look("v0.4.0", 1, 0.2), "")
	careForFriends(os.Stdout)

	if len(w.caughtUp) != 0 {
		t.Errorf("heavy work on a friend that is away or low on disk: %v", w.caughtUp)
	}
	if d := deedsOf("box"); !strings.Contains(d, "waits: it is low on disk") {
		t.Errorf("box deeds: %s", d)
	}
	if why := friendGuard("box", []string{"spawn", "x"}); !strings.Contains(why, "low on disk") {
		t.Errorf("a new session on a full friend: %q", why)
	}
	if why := friendGuard("box", []string{"list"}); why != "" {
		t.Errorf("a light command is fine: %q", why)
	}

	// vant comes back, still on the old maren
	w.sees("vant", look("v0.4.0", 40, 0.3), "")
	careForFriends(os.Stdout)
	if strings.Join(w.caughtUp, ",") != "vant@v0.5.0-3-gabc1234" {
		t.Errorf("caught up: %v", w.caughtUp)
	}
	d := deedsOf("vant")
	for _, want := range []string{"came back after 3 days away", "caught up: maren v0.5.0-3-gabc1234 (it had v0.4.0)"} {
		if !strings.Contains(d, want) {
			t.Errorf("vant deeds lack %q: %s", want, d)
		}
	}
	// the same again: nothing more to do, nothing said twice
	careForFriends(os.Stdout)
	if len(w.caughtUp) != 1 || strings.Count(deedsOf("box"), "waits") != 1 {
		t.Errorf("second round did more: %v %s", w.caughtUp, deedsOf("box"))
	}
	if f := hosts.LoadCare()["vant"]; f == nil || f.Old || !f.Reachable {
		t.Errorf("vant after care: %+v", f)
	}
}

// A busy friend gets nothing heavy either; a newer maren there is never
// brought back.
func TestBusyOrNewerFriendIsLeftAlone(t *testing.T) {
	w := newFriendWorld(t)
	w.sees("box", look("v0.4.0", 40, 9), "")
	w.sees("vant", look("v0.6.0", 40, 0.1), "")
	careForFriends(os.Stdout)
	if len(w.caughtUp) != 0 {
		t.Errorf("caught up: %v", w.caughtUp)
	}
	if !strings.Contains(deedsOf("box"), "it is busy") {
		t.Errorf("box: %s", deedsOf("box"))
	}
	if f := hosts.LoadCare()["vant"]; f == nil || f.Old || f.Version != "v0.6.0" {
		t.Errorf("a newer maren is not old: %+v", f)
	}
}

// A tide may bring a friend a newer maren between the round's look and its
// catch-up: the catch-up looks again under the landing lock and does not
// bring it back.
func TestCatchUpNeverBringsBack(t *testing.T) {
	w := newFriendWorld(t)
	w.sees("vant", look("v0.4.0", 40, 0.1), look("v0.5.0-9-g9999999", 40, 0.1))
	careForFriends(os.Stdout)
	if len(w.caughtUp) != 0 {
		t.Errorf("brought back: %v", w.caughtUp)
	}
	if f := hosts.LoadCare()["vant"]; f == nil || f.Old || f.Version != "v0.5.0-9-g9999999" {
		t.Errorf("vant: %+v", f)
	}
}

// A long round does not wipe what was written meanwhile (here: the tide's
// deed while the round worked).
func TestCareRoundKeepsOthersDeeds(t *testing.T) {
	w := newFriendWorld(t)
	w.sees("vant", look("v0.4.0", 40, 0.1), "")
	catchUpFriend = func(h *hosts.Host, ver string) error {
		hosts.UpdateCare(func(c map[string]*hosts.Friend) { hosts.Of(c, "vant").Note(time.Now(), "the tide brought maren x") })
		w.mu.Lock()
		defer w.mu.Unlock()
		w.caughtUp = append(w.caughtUp, h.Name)
		return nil
	}
	careForFriends(os.Stdout)
	d := deedsOf("vant")
	if !strings.Contains(d, "the tide brought maren x") || !strings.Contains(d, "caught up") {
		t.Errorf("deeds: %s", d)
	}
}

func TestFriendFlagForwards(t *testing.T) {
	newFriendWorld(t)
	for _, args := range [][]string{{"list", "--friend", "nope"}, {"list", "--friend=nope"}, {"list", "--host", "nope"}} {
		if code, handled := forward(args); !handled || code != 1 {
			t.Errorf("%q: handled %v code %d (want: unknown friend)", args, handled, code)
		}
	}
	if _, handled := forward([]string{"friend", "list"}); handled {
		t.Error("maren friend runs here")
	}
	if n := friendFlag(nil, "friend"); n != "host" {
		t.Errorf("--friend is --host: %q", n)
	}
}

// Two deeds noted at the same instant (a coarse clock: Windows) are both
// known, so a round that starts at that instant adds neither again.
func TestKeepCareSameInstantDeeds(t *testing.T) {
	newFriendWorld(t)
	hs, err := hosts.Load()
	if err != nil {
		t.Fatal(err)
	}
	at := time.Now()
	hosts.UpdateCare(func(c map[string]*hosts.Friend) {
		f := hosts.Of(c, "vant")
		f.Note(at, "could not update pi 1.5.0 to 1.6.0 (it keeps 1.5.0)")
		f.Note(at, "something else")
	})
	keepCare(hs, hosts.LoadCare(), at) // a round that started at that instant
	if d := deedsOf("vant"); d != "could not update pi 1.5.0 to 1.6.0 (it keeps 1.5.0) | something else" {
		t.Errorf("deeds: %s", d)
	}
}
