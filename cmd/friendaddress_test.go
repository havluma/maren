package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/havluma/maren/internal/hosts"
	"github.com/havluma/maren/internal/hosts/hoststest"
)

const (
	vantLAN = "user@192.168.100.20"
	vantTS  = "user@vant.tail1234.ts.net"
)

// vantWithTwoAddresses is a home with one friend, vant, on the LAN first
// and then over Tailscale, reached through a fake ssh.
func vantWithTwoAddresses(t *testing.T) *hoststest.Fake {
	t.Helper()
	home := t.TempDir()
	t.Setenv("MAREN_HOME", home)
	toml := "[hosts.vant]\ntype = \"ssh\"\ntarget = \"" + vantLAN + "\"\nalso = [\"" + vantTS + "\"]\n"
	if err := os.WriteFile(filepath.Join(home, "hosts.toml"), []byte(toml), 0o600); err != nil {
		t.Fatal(err)
	}
	return hoststest.New(t, look("v0.5.0", 50, 0.2))
}

func vantsLook(t *testing.T) hosts.Health {
	t.Helper()
	hs, err := hosts.Load()
	if err != nil {
		t.Fatal(err)
	}
	return lookAtFriends(hs)["vant"].Health
}

func TestFriendLANDownTailscaleUsed(t *testing.T) {
	f := vantWithTwoAddresses(t)
	f.Down(vantLAN)
	hl := vantsLook(t)
	if !hl.Reachable || hl.Via != vantTS || hl.Version != "v0.5.0" {
		t.Fatalf("look: %+v, want reached via %s", hl, vantTS)
	}
	hs, _ := hosts.Load()
	if w := friendWhere(hs["vant"], hl); w != "ssh via tailscale" {
		t.Errorf("where: %q", w)
	}
	if how := friendHow(hl, hl.Checked); !strings.HasPrefix(how, "well via tailscale (LAN ✗ timeout) · ") {
		t.Errorf("how: %q", how)
	}
	ways := friendWays(hs["vant"], hl)
	if len(ways) != 2 || !strings.Contains(ways[0], "  LAN ✗ timeout\t"+vantLAN) || !strings.Contains(ways[1], "▸ tailscale ✓ ") || !strings.Contains(ways[1], " ms\t"+vantTS) {
		t.Errorf("ways: %q", ways)
	}
	// the next call goes straight to Tailscale: the dead LAN is not tried again
	f.Reset()
	if v, err := hostVersion(hs["vant"]); err != nil || !strings.Contains(v, "v0.5.0") {
		t.Errorf("version: %q %v", v, err)
	}
	if c := f.Calls(); len(c) != 1 || !strings.HasPrefix(c[0], vantTS+" ") {
		t.Errorf("calls: %q", c)
	}
}

func TestFriendThatMovesIsFoundAgain(t *testing.T) {
	f := vantWithTwoAddresses(t)
	if hl := vantsLook(t); hl.Via != vantLAN {
		t.Fatalf("both answer: via %q, want the LAN", hl.Via)
	}
	// vant leaves the LAN: the remembered address fails, and the look chooses again
	f.Down(vantLAN)
	if hl := vantsLook(t); !hl.Reachable || hl.Via != vantTS {
		t.Errorf("after moving: %+v", hl)
	}
}

func TestFriendAllAddressesDownIsSilent(t *testing.T) {
	f := vantWithTwoAddresses(t)
	f.Down(vantLAN, vantTS)
	hl := vantsLook(t)
	if hl.Reachable {
		t.Fatal("reachable with every address down")
	}
	if how := friendHow(hl, hl.Checked); !strings.HasPrefix(how, "silent") || !strings.Contains(how, "none answered: LAN ✗ timeout, tailscale ✗ timeout") {
		t.Errorf("how: %q", how)
	}
	hs, _ := hosts.Load()
	if w := friendWhere(hs["vant"], hl); w != "ssh, 2 ways" {
		t.Errorf("where: %q", w)
	}
	if hl.Offline {
		t.Error("offline, with the network there")
	}
}

// A failed way is tried again at the next look: home again, the LAN is used.
func TestFriendFailedWayIsTriedAgain(t *testing.T) {
	f := vantWithTwoAddresses(t)
	f.Down(vantLAN)
	if hl := vantsLook(t); hl.Via != vantTS {
		t.Fatalf("away: via %q", hl.Via)
	}
	f.Down()
	hl := vantsLook(t)
	if hl.Via != vantLAN || len(hl.Ways) != 2 || !hl.Ways[0].OK || !hl.Ways[1].OK {
		t.Errorf("home again: %+v", hl)
	}
	if how := friendHow(hl, hl.Checked); !strings.HasPrefix(how, "well via LAN · ") {
		t.Errorf("how: %q", how)
	}
}

// With no network here, the friends are not called silent: this machine is offline.
func TestFriendsWhenThisMachineIsOffline(t *testing.T) {
	f := vantWithTwoAddresses(t)
	f.Down(vantLAN, vantTS)
	f.Why("Network is unreachable")
	hl := vantsLook(t)
	if hl.Reachable || !hl.Offline {
		t.Fatalf("look: %+v", hl)
	}
	if how := friendHow(hl, hl.Checked); !strings.Contains(how, "this machine is offline") || strings.Contains(how, "silent") {
		t.Errorf("how: %q", how)
	}
	// long silent as far as the care knows: still only the offline line
	hosts.UpdateCare(func(c map[string]*hosts.Friend) { c["vant"].LastSeen = time.Now().Add(-72 * time.Hour) })

	// timeouts on every way, and no route out from here: offline too
	f.Why("")
	hosts.Offline = func() bool { return true }
	if hl := vantsLook(t); !hl.Offline {
		t.Errorf("no route out: %+v", hl)
	}

	// back online: it was us who were away, not vant
	hosts.Offline = func() bool { return false }
	f.Down()
	if hl := vantsLook(t); !hl.Reachable || hl.Offline {
		t.Fatalf("back online: %+v", hl)
	}
	for _, d := range hosts.LoadCare()["vant"].Deeds {
		if strings.Contains(d.Text, "came back") {
			t.Errorf("deed after our own time offline: %q", d.Text)
		}
	}
}

func TestFriendAddWithSeveralAddresses(t *testing.T) {
	t.Setenv("MAREN_HOME", t.TempDir())
	hoststest.New(t, "maren version v0.5.0\n")
	old := hostAddOpts
	t.Cleanup(func() { hostAddOpts = old })
	hostAddOpts.ssh = []string{vantLAN, vantTS}
	if err := hostAddCmd.RunE(hostAddCmd, []string{"vant"}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(os.Getenv("MAREN_HOME"), "hosts.toml"))
	if s := string(b); !strings.Contains(s, `target = "`+vantLAN+`"`) || !strings.Contains(s, vantTS) {
		t.Errorf("hosts.toml (the first address stays target for older marens):\n%s", s)
	}
	run := func(args ...string) {
		t.Helper()
		if err := friendAddressCmd.RunE(friendAddressCmd, args); err != nil {
			t.Fatal(err)
		}
	}
	addrs := func() string {
		hs, _ := hosts.Load()
		return strings.Join(hs["vant"].Addresses(), ",")
	}
	run("vant", "rm", vantLAN)
	if a := addrs(); a != vantTS {
		t.Errorf("after rm: %s", a)
	}
	friendAddressFirst = true
	t.Cleanup(func() { friendAddressFirst = false })
	run("vant", "add", vantLAN)
	if a := addrs(); a != vantLAN+","+vantTS {
		t.Errorf("after add --first: %s", a)
	}
	run("vant")
	for _, bad := range [][]string{{"vant", "rm", "nope"}, {"vant", "add", "-oProxyCommand=calc"}, {"vant", "add", "a b"}, {"vant", "add", ""}, {"vant", "drop", "x"}} {
		if err := friendAddressCmd.RunE(friendAddressCmd, bad); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
	run("vant", "rm", vantTS)
	if err := friendAddressCmd.RunE(friendAddressCmd, []string{"vant", "rm", vantLAN}); err == nil || !strings.Contains(err.Error(), "only address") {
		t.Errorf("removing the only address: %v", err)
	}
	hostAddOpts.ssh = []string{"-oProxyCommand=calc"}
	if err := hostAddCmd.RunE(hostAddCmd, []string{"evil"}); err == nil {
		t.Error("an address that is an ssh option was added")
	}
}

// One that answered on an address that was removed since is not shown as "0 of 2".
func TestFriendWhereAfterRemoval(t *testing.T) {
	h := &hosts.Host{Type: "ssh", Target: vantLAN, Also: []string{vantTS}}
	if w := friendWhere(h, hosts.Health{Reachable: true, Via: "user@old"}); w != h.Describe() {
		t.Errorf("where: %q", w)
	}
}

// After this machine slept, the first look often fails for want of network:
// vant is not called away, and no "came back" follows.
func TestFriendFirstLookAfterSleepIsNotSilence(t *testing.T) {
	f := vantWithTwoAddresses(t)
	if hl := vantsLook(t); !hl.Reachable {
		t.Fatalf("first look: %+v", hl)
	}
	hosts.UpdateCare(func(c map[string]*hosts.Friend) {
		c["vant"].Checked = time.Now().Add(-3 * time.Hour)
		c["vant"].LastSeen = time.Now().Add(-3 * time.Hour)
	})
	f.Down(vantLAN, vantTS)
	if hl := vantsLook(t); hl.Reachable || !hl.Offline {
		t.Fatalf("after sleep: %+v", hl)
	}
	f.Down()
	if hl := vantsLook(t); !hl.Reachable {
		t.Fatalf("back: %+v", hl)
	}
	for _, d := range hosts.LoadCare()["vant"].Deeds {
		if strings.Contains(d.Text, "came back") {
			t.Errorf("deed after our own sleep: %q", d.Text)
		}
	}
	// a normal while later, a failed look tells the truth: vant is silent
	f.Down(vantLAN, vantTS)
	if hl := vantsLook(t); hl.Reachable || hl.Offline {
		t.Fatalf("second look: %+v", hl)
	}
}
