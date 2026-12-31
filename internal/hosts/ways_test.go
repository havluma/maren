package hosts

import (
	"errors"
	"testing"
)

func TestWhyFailed(t *testing.T) {
	for stderr, want := range map[string]string{
		"ssh: connect to host 192.168.100.20 port 22: Connection timed out":         "timeout",
		"ssh: connect to host 192.168.100.20 port 22: Connection refused":           "refused",
		"ssh: Could not resolve hostname vant: Name or service not known":           "name not found",
		"ssh: connect to host 192.168.100.20 port 22: Network is unreachable":       "no network",
		"ssh: connect to host 192.168.100.20 port 22: No route to host":             "no route",
		"user@192.168.100.20: Permission denied (publickey,password).":              "no key login",
		"Host key verification failed.":                                             "host key unknown",
		"ssh: something nobody has seen before, and it goes on and on and on there": "something nobody has seen bef…",
	} {
		if got := WhyFailed(stderr, errors.New("exit status 255")); got != want {
			t.Errorf("%q: %q, want %q", stderr, got, want)
		}
	}
	if got := WhyFailed("", errors.New("exit status 255")); got != "exit status 255" {
		t.Errorf("no stderr: %q", got)
	}
}

func TestWayLabels(t *testing.T) {
	ws := []Way{{Addr: "user@192.168.100.20", Net: "LAN"}, {Addr: "user@vant", Net: "tailscale"}}
	if l := WayLabels(ws); l[0] != "LAN" || l[1] != "tailscale" {
		t.Errorf("labels: %q", l)
	}
	ws = []Way{{Addr: "user@10.0.0.2", Net: "LAN"}, {Addr: "user@10.0.0.3", Net: "LAN"}, {Addr: "user@far"}}
	if l := WayLabels(ws); l[0] != "10.0.0.2" || l[1] != "10.0.0.3" || l[2] != "far" {
		t.Errorf("labels sharing a network: %q", l)
	}
	if s := (Way{OK: true, Ms: 12}).State(); s != "✓ 12 ms" {
		t.Errorf("state: %q", s)
	}
	if s := (Way{Why: "timeout"}).State(); s != "✗ timeout" {
		t.Errorf("state: %q", s)
	}
}

// Only a want of network says this machine is offline; a friend that
// refuses the login is its own problem, even with no route out from here
// (e.g. a machine on a LAN without internet).
func TestNoNetwork(t *testing.T) {
	old := Offline
	t.Cleanup(func() { Offline = old })
	routeOut := true
	Offline = func() bool { return !routeOut }
	cases := []struct {
		ways     []Way
		routeOut bool
		want     bool
	}{
		{[]Way{{Why: "no network"}, {Why: "no network"}}, true, true},
		{[]Way{{Why: "timeout"}, {Why: "name not found"}}, true, false},
		{[]Way{{Why: "timeout"}, {Why: "name not found"}}, false, true},
		{[]Way{{Why: "timeout"}, {Why: "no key login"}}, false, false},
		{[]Way{{Why: "no network"}, {OK: true}}, false, false},
		{nil, false, true},
		{nil, true, false},
	}
	for _, c := range cases {
		routeOut = c.routeOut
		if got := NoNetwork(c.ways); got != c.want {
			t.Errorf("%+v, route out %v: %v, want %v", c.ways, c.routeOut, got, c.want)
		}
	}
}
