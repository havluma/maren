package hosts_test

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/havluma/maren/internal/hosts"
	"github.com/havluma/maren/internal/hosts/hoststest"
)

func TestMain(m *testing.M) {
	hoststest.Run()
	os.Exit(m.Run())
}

func vant() *hosts.Host {
	return &hosts.Host{Name: "vant", Type: "ssh", Target: "user@192.168.100.20", Also: []string{"user@vant"}}
}

func TestOneAddressIsNotTried(t *testing.T) {
	t.Setenv("MAREN_HOME", t.TempDir())
	f := hoststest.New(t, "")
	h := &hosts.Host{Name: "box", Type: "ssh", Target: "user@10.0.0.2"}
	if a := h.Address(); a != "user@10.0.0.2" {
		t.Errorf("address %q", a)
	}
	if c := f.Calls(); len(c) != 0 {
		t.Errorf("a friend with one address is not tried: %q", c)
	}
}

// The LAN address is used when it answers; when it is down the Tailscale
// one is, and that is remembered (no new tries) until it is forgotten.
func TestAddressesAreTriedInOrder(t *testing.T) {
	t.Setenv("MAREN_HOME", t.TempDir())
	f := hoststest.New(t, "")
	h := vant()
	if a := h.Address(); a != "user@192.168.100.20" {
		t.Errorf("both answer: %q, want the first", a)
	}
	hosts.ForgetRoute("vant")
	f.Down("user@192.168.100.20")
	if a, remembered := h.Route(); a != "user@vant" || remembered {
		t.Errorf("first down: %q (remembered %v), want the second", a, remembered)
	}
	f.Reset()
	c, err := h.MarenCmd([]string{"--version"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(c.Args, " "), " user@vant ") {
		t.Errorf("command goes to %q", c.Args)
	}
	if calls := f.Calls(); len(calls) != 0 {
		t.Errorf("the route is remembered, nothing is tried again: %q", calls)
	}
	if _, remembered := h.Route(); !remembered {
		t.Error("route not remembered")
	}
	// a changed list of addresses is chosen from again
	h.Also = []string{"user@vant.tail1234.ts.net"}
	if a, remembered := h.Route(); a != "user@vant.tail1234.ts.net" || remembered {
		t.Errorf("new list: %q (remembered %v)", a, remembered)
	}
}

func TestNoAddressAnswers(t *testing.T) {
	t.Setenv("MAREN_HOME", t.TempDir())
	f := hoststest.New(t, "")
	f.Down("user@192.168.100.20", "user@vant")
	h := vant()
	if a, remembered := h.Route(); a != "user@192.168.100.20" || remembered {
		t.Errorf("none answers: %q, want the first (its call says what is wrong)", a)
	}
	if _, remembered := h.Route(); remembered {
		t.Error("a dead route is not remembered")
	}
}

func TestSetAddresses(t *testing.T) {
	h := &hosts.Host{}
	h.SetAddresses([]string{"a", " b ", "a", "", "c"})
	if h.Target != "a" || strings.Join(h.Also, ",") != "b,c" {
		t.Errorf("target %q also %q", h.Target, h.Also)
	}
	h.Type = "ssh"
	if d := h.Describe(); d != "ssh a (+2 more)" {
		t.Errorf("describe %q", d)
	}
}

func TestNetworkOf(t *testing.T) {
	for addr, want := range map[string]string{
		"user@192.168.100.20":       "LAN",
		"user@100.101.102.103":      "tailscale",
		"user@vant.tail1234.ts.net": "tailscale",
		"10.0.0.2":                  "LAN",
		"user@8.8.8.8":              "",
		"box.local":                 "LAN",
	} {
		if got := hosts.NetworkOf(addr); got != want {
			t.Errorf("%s: %q, want %q", addr, got, want)
		}
	}
}

// A failed ssh connection (exit 255) forgets the remembered address; other
// failures (the command failed there) do not.
func TestFailedForgetsTheRoute(t *testing.T) {
	t.Setenv("MAREN_HOME", t.TempDir())
	f := hoststest.New(t, "")
	f.Down("user@192.168.100.20")
	h := vant()
	h.Address()
	h.Failed(errors.New("exit status 1"))
	if _, ok := h.Remembered(); !ok {
		t.Fatal("a failing command forgot the route")
	}
	h.Failed(errors.New("exit status 255"))
	if _, ok := h.Remembered(); ok {
		t.Error("a failed connection did not forget the route")
	}
}

func TestValidAddress(t *testing.T) {
	for _, a := range []string{"user@192.168.100.20", "box", "user@vant.tail1234.ts.net", "user@[fd7a::1]"} {
		if err := hosts.ValidAddress(a); err != nil {
			t.Errorf("%s: %v", a, err)
		}
	}
	for _, a := range []string{"", "-oProxyCommand=x", "a b", "a\nb"} {
		if hosts.ValidAddress(a) == nil {
			t.Errorf("%q is valid", a)
		}
	}
}
