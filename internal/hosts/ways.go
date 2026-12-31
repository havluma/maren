package hosts

// The ways to a friend: each of its ssh addresses (e.g. LAN, then
// Tailscale) is tried at every look, so maren can say which one works now
// and why the others do not (a way that failed is tried again next time).

import (
	"bytes"
	"context"
	"net"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Way is how one address of a friend did at a look.
type Way struct {
	Addr string `json:"addr"`
	Net  string `json:"net,omitempty"` // "LAN", "tailscale" or "" (unknown)
	OK   bool   `json:"ok"`
	Ms   int    `json:"ms,omitempty"`  // how long logging in took
	Why  string `json:"why,omitempty"` // why it failed, short: "timeout", "refused", ...
}

// TryWays tries every address at once and says how each did, in order.
func (h *Host) TryWays() []Way {
	addrs := h.Addresses()
	out := make([]Way, len(addrs))
	var wg sync.WaitGroup
	for i, a := range addrs {
		wg.Add(2)
		go func(i int, a string) {
			defer wg.Done()
			out[i].Addr = a
			out[i].OK, out[i].Ms, out[i].Why = h.try(a)
		}(i, a)
		go func(i int, a string) {
			defer wg.Done()
			out[i].Net = NetworkOf(a)
		}(i, a)
	}
	wg.Wait()
	return out
}

// try logs in to addr once (no prompts) and says how it went.
func (h *Host) try(addr string) (ok bool, ms int, why string) {
	ctx, cancel := context.WithTimeout(context.Background(), tryTotal)
	defer cancel()
	args := []string{"-o", "BatchMode=yes", "-o", "ConnectTimeout=" + strconv.Itoa(tryConnect)}
	if h.Port > 0 {
		args = append(args, "-p", strconv.Itoa(h.Port))
	}
	args = append(args, addr, "true")
	c := exec.CommandContext(ctx, SSH, args...)
	var errb bytes.Buffer
	c.Stderr = &errb
	start := time.Now()
	err := c.Run()
	if err == nil {
		ms = int(time.Since(start).Milliseconds())
		if ms < 1 {
			ms = 1
		}
		return true, ms, ""
	}
	if ctx.Err() != nil {
		return false, 0, "timeout"
	}
	return false, 0, WhyFailed(errb.String(), err)
}

// WhyFailed is the short reason an ssh login failed, from what ssh said.
func WhyFailed(stderr string, err error) string {
	low := strings.ToLower(stderr)
	has := func(s ...string) bool {
		for _, x := range s {
			if strings.Contains(low, x) {
				return true
			}
		}
		return false
	}
	switch {
	case has("network is unreachable", "network unreachable"):
		return "no network"
	case has("could not resolve", "name or service not known", "nodename nor servname", "no address associated", "temporary failure in name resolution"):
		return "name not found"
	case has("timed out"):
		return "timeout"
	case has("connection refused"):
		return "refused"
	case has("no route to host"):
		return "no route"
	case has("host key verification failed", "remote host identification has changed"):
		return "host key unknown"
	case has("permission denied"):
		return "no key login"
	case has("connection closed", "connection reset"):
		return "closed"
	}
	l, _, _ := strings.Cut(strings.TrimSpace(stderr), "\n")
	if l = strings.TrimPrefix(strings.TrimSpace(l), "ssh: "); l != "" {
		if len(l) > 30 {
			l = l[:29] + "…"
		}
		return l
	}
	if err != nil {
		return err.Error()
	}
	return "no answer"
}

// Use remembers addr as the way to a friend with several (as Route would
// after choosing it), so the calls after a look go straight there.
func (h *Host) Use(addr string) {
	addrs := h.Addresses()
	if len(addrs) < 2 {
		return
	}
	routeMu.Lock()
	defer routeMu.Unlock()
	all := loadRoutes()
	all[h.Name] = route{Addresses: strings.Join(addrs, "\n"), Via: addr, At: time.Now()}
	saveRoutes(all)
}

// FirstWay is the first way that worked ("" when none did).
func FirstWay(ways []Way) string {
	for _, w := range ways {
		if w.OK {
			return w.Addr
		}
	}
	return ""
}

// WayLabels names each way short: its network ("LAN", "tailscale"), or
// its host when the network is not known or two ways share it.
func WayLabels(ways []Way) []string {
	n := map[string]int{}
	for _, w := range ways {
		n[w.Net]++
	}
	out := make([]string, len(ways))
	for i, w := range ways {
		if w.Net != "" && n[w.Net] == 1 {
			out[i] = w.Net
			continue
		}
		host := w.Addr
		if k := strings.LastIndex(host, "@"); k >= 0 {
			host = host[k+1:]
		}
		out[i] = host
	}
	return out
}

// State is a way's state, short: "✓ 12 ms" or "✗ timeout".
func (w Way) State() string {
	if w.OK {
		return "✓ " + strconv.Itoa(w.Ms) + " ms"
	}
	if w.Why == "" {
		return "✗"
	}
	return "✗ " + w.Why
}

// Offline reports whether this machine has no network at all (no route
// out); tests stand in for it.
var Offline = func() bool {
	for _, a := range []string{"1.1.1.1:53", "[2606:4700:4700::1111]:53"} {
		// a udp "dial" sends nothing: it only asks for a route
		if c, err := net.DialTimeout("udp", a, time.Second); err == nil {
			c.Close()
			return false
		}
	}
	return true
}

// NoNetwork reports whether ways that all failed say this machine is
// offline: each failed for want of network (a refused login or an unknown
// host key is the friend's problem, never ours), and either every one said
// "no network" or there is no route out from here at all. Without ways
// only the route out is asked.
func NoNetwork(ways []Way) bool {
	all := len(ways) > 0
	for _, w := range ways {
		switch {
		case w.OK:
			return false
		case w.Why == "no network":
		case w.Why == "timeout", w.Why == "name not found", w.Why == "no route":
			all = false
		default:
			return false
		}
	}
	return all || Offline()
}
