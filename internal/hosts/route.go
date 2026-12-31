package hosts

// A friend may have several ssh addresses (e.g. its LAN address first, then
// its Tailscale name), tried in order: the first that answers quickly is
// used, and remembered for a while (~/.maren/routes.json) so every call does
// not wait for the dead one again.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/havluma/maren/internal/config"
)

// SSH and SCP are the programs used to reach ssh friends (tests stand in for them).
var (
	SSH = "ssh"
	SCP = "scp"
)

const (
	// RouteKeep is how long a chosen address is remembered.
	RouteKeep = 5 * time.Minute
	// tryConnect is the connect timeout when trying an address.
	tryConnect = 3
	tryTotal   = 8 * time.Second
)

// Addresses are the friend's ssh addresses in the order they are tried:
// target first, then also.
func (h *Host) Addresses() []string {
	var out []string
	seen := map[string]bool{}
	for _, a := range append([]string{h.Target}, h.Also...) {
		if a = strings.TrimSpace(a); a != "" && !seen[a] {
			seen[a] = true
			out = append(out, a)
		}
	}
	return out
}

// SetAddresses sets the addresses in order (the first becomes target, so
// older marens keep using it).
func (h *Host) SetAddresses(addrs []string) {
	h.Target, h.Also = "", nil
	for i, a := range (&Host{Also: addrs}).Addresses() {
		if i == 0 {
			h.Target = a
		} else {
			h.Also = append(h.Also, a)
		}
	}
}

// ValidAddress checks an ssh address (user@host or an ssh config alias):
// not empty, no spaces, and not starting with '-' (ssh would take it for an
// option, e.g. -oProxyCommand=...).
func ValidAddress(a string) error {
	switch {
	case a == "":
		return errors.New("empty ssh address")
	case strings.HasPrefix(a, "-"):
		return fmt.Errorf("invalid ssh address %q: it must not start with '-'", a)
	case strings.IndexFunc(a, func(r rune) bool { return r <= ' ' || r == 0x7f }) >= 0:
		return fmt.Errorf("invalid ssh address %q: no spaces or control characters", a)
	}
	return nil
}

type route struct {
	Addresses string    `json:"addresses"` // the list it was chosen from
	Via       string    `json:"via"`
	At        time.Time `json:"at"`
}

var routeMu sync.Mutex

func routesPath() string { return filepath.Join(config.Home(), "routes.json") }

func loadRoutes() map[string]route {
	out := map[string]route{}
	if b, err := os.ReadFile(routesPath()); err == nil {
		_ = json.Unmarshal(b, &out)
	}
	return out
}

func saveRoutes(r map[string]route) {
	if err := os.MkdirAll(config.Home(), 0o755); err != nil {
		return
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return
	}
	tmp := routesPath() + "." + strconv.Itoa(os.Getpid()) + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		if os.Rename(tmp, routesPath()) != nil {
			_ = os.Remove(tmp)
		}
	}
}

// Remembered is the address a friend with several uses now, from memory
// only (nothing is tried; ok is false when none is remembered).
func (h *Host) Remembered() (addr string, ok bool) {
	routeMu.Lock()
	r, found := loadRoutes()[h.Name]
	routeMu.Unlock()
	if !found || r.Addresses != strings.Join(h.Addresses(), "\n") || time.Since(r.At) >= RouteKeep || r.At.After(time.Now().Add(time.Minute)) {
		return "", false
	}
	return r.Via, true
}

// Address is the ssh address to use now (see Route).
func (h *Host) Address() string {
	a, _ := h.Route()
	return a
}

// Route picks the address to use: the remembered one while fresh, else the
// first that answers. remembered says it came from memory (a failure with
// it may mean the friend moved: ForgetRoute and try again). When none
// answers, the first address is used (its call says what is wrong).
func (h *Host) Route() (addr string, remembered bool) {
	addrs := h.Addresses()
	switch len(addrs) {
	case 0:
		return h.Target, false
	case 1:
		return addrs[0], false // e.g. only 'also' (a hand-edited hosts.toml)
	}
	key := strings.Join(addrs, "\n")
	if via, ok := h.Remembered(); ok {
		return via, true
	}
	via := h.pick(addrs)
	routeMu.Lock()
	defer routeMu.Unlock()
	all := loadRoutes()
	if via == "" {
		delete(all, h.Name)
		saveRoutes(all)
		return addrs[0], false
	}
	all[h.Name] = route{Addresses: key, Via: via, At: time.Now()}
	saveRoutes(all)
	return via, false
}

// ForgetRoute forgets the remembered address of a friend.
func ForgetRoute(name string) {
	routeMu.Lock()
	defer routeMu.Unlock()
	all := loadRoutes()
	if _, ok := all[name]; ok {
		delete(all, name)
		saveRoutes(all)
	}
}

// Failed is told about a failed ssh call: when ssh itself failed (exit
// 255: no connection) the remembered address is forgotten, so the next
// call chooses again.
func (h *Host) Failed(err error) {
	var ee *exec.ExitError
	if h == nil || h.Type != "ssh" || len(h.Also) == 0 || err == nil {
		return
	}
	if errors.As(err, &ee) && ee.ExitCode() == 255 || strings.Contains(err.Error(), "exit status 255") {
		ForgetRoute(h.Name)
	}
}

// pick tries all addresses at once and returns the first in order that
// answered ("" when none did).
func (h *Host) pick(addrs []string) string {
	ok := make([]chan bool, len(addrs))
	for i, a := range addrs {
		ok[i] = make(chan bool, 1)
		go func(a string, c chan bool) { c <- h.answers(a) }(a, ok[i])
	}
	for i := range addrs {
		if <-ok[i] {
			return addrs[i]
		}
	}
	return ""
}

// answers reports whether ssh logs in to addr quickly (without prompts).
func (h *Host) answers(addr string) bool {
	ok, _, _ := h.try(addr)
	return ok
}

// NetworkOf says which kind of network an ssh address is on: "tailscale"
// (100.64.0.0/10, *.ts.net), "LAN" (private addresses, *.local, *.lan), or
// "" when it cannot tell. Names are looked up briefly.
func NetworkOf(addr string) string {
	host := addr
	if i := strings.LastIndex(host, "@"); i >= 0 {
		host = host[i+1:]
	}
	host = strings.Trim(strings.ToLower(host), "[]")
	switch {
	case host == "":
		return ""
	case strings.HasSuffix(host, ".ts.net"):
		return "tailscale"
	case strings.HasSuffix(host, ".local"), strings.HasSuffix(host, ".lan"):
		return "LAN"
	}
	ips := []net.IP{net.ParseIP(host)}
	if ips[0] == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		found, err := net.DefaultResolver.LookupIP(ctx, "ip", host)
		if err != nil || len(found) == 0 {
			return ""
		}
		ips = found
	}
	_, cgnat, _ := net.ParseCIDR("100.64.0.0/10")
	_, tsv6, _ := net.ParseCIDR("fd7a:115c:a1e0::/48")
	for _, ip := range ips {
		if cgnat.Contains(ip) || tsv6.Contains(ip) {
			return "tailscale"
		}
	}
	for _, ip := range ips {
		if ip.IsPrivate() || ip.IsLinkLocalUnicast() {
			return "LAN"
		}
	}
	return ""
}
