package hosts

// A host is a friend: open water next to our sea, that maren protects and
// cares for. This file is what maren knows about how each friend is (one
// short look: is it there, which maren, how much disk, how busy) and what
// maren did for it lately. It lives in ~/.maren/friends.json.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/havluma/maren/internal/config"
)

// Thresholds of care: below LowDisk free or above BusyLoad per CPU, maren
// keeps heavy work (builds, updates, washing, new sessions) away.
const (
	LowDisk    int64   = 2 << 30 // 2 GiB
	BusyLoad   float64 = 1.5     // 1-minute load per CPU
	SilentLong         = 24 * time.Hour
	keepDeeds          = 12
)

// Health is how a friend is, as of Checked.
type Health struct {
	Reachable bool      `json:"reachable"`
	Problem   string    `json:"problem,omitempty"` // why it did not answer
	Via       string    `json:"via,omitempty"`     // the address that answered (a friend with several)
	Ways      []Way     `json:"ways,omitempty"`    // how each address did (a friend with several)
	Offline   bool      `json:"offline,omitempty"` // this machine was offline: the friend was not reached
	Version   string    `json:"version,omitempty"` // its maren (last known)
	DiskFree  int64     `json:"disk_free,omitempty"`
	Load      float64   `json:"load,omitempty"`
	CPUs      int       `json:"cpus,omitempty"`
	Swept     int       `json:"-"` // leftovers removed by this look
	Checked   time.Time `json:"checked"`
	LastSeen  time.Time `json:"last_seen,omitzero"`
	Old       bool      `json:"old,omitempty"` // runs an older maren than ours
	Pi        string    `json:"pi,omitempty"`  // its pi, the agent (last known)
	PiLooked  bool      `json:"-"`             // this look asked for pi (Pi "": none there)
	// Keys are the names in its keyring (never values); KeysLooked: its
	// maren could say (an older one cannot).
	Keys       []string `json:"keys,omitempty"`
	KeysLooked bool     `json:"keys_looked,omitempty"`
	// AnthropicEnv: ANTHROPIC_API_KEY is set there (the oar's fallback;
	// only whether, never the value).
	AnthropicEnv bool `json:"anthropic_env,omitempty"`
	// OarLogin: the oar is signed in to a Claude subscription there
	// (maren oar login), its first way in before any key.
	OarLogin bool `json:"oar_login,omitempty"`
}

// Deed is something maren did (or did not do) for a friend.
type Deed struct {
	At   time.Time `json:"at"`
	Text string    `json:"text"`
}

// Friend is the care record of one friend.
type Friend struct {
	Health
	Deeds []Deed `json:"deeds,omitempty"`
}

// LowOnDisk reports whether the friend has little disk left (known only
// when it answered once with a size).
func (f Health) LowOnDisk() bool { return f.DiskFree > 0 && f.DiskFree < LowDisk }

// Busy reports whether the friend's load is high for its CPUs.
func (f Health) Busy() bool {
	cpus := f.CPUs
	if cpus <= 0 {
		cpus = 1
	}
	return f.Load/float64(cpus) > BusyLoad
}

// Burdened says why heavy work should stay away ("" when it may come).
func (f Health) Burdened() string {
	switch {
	case !f.Reachable:
		return "it does not answer"
	case f.LowOnDisk():
		return "it is low on disk (" + GB(f.DiskFree) + " free)"
	case f.Busy():
		return fmt.Sprintf("it is busy (load %.1f on %d CPUs)", f.Load, max(f.CPUs, 1))
	}
	return ""
}

// Silent reports whether the friend has not answered for a long while.
func (f Health) Silent(now time.Time) bool {
	return !f.Reachable && !f.LastSeen.IsZero() && now.Sub(f.LastSeen) > SilentLong
}

// GB is a size in gigabytes, e.g. "1.4 GB".
func GB(b int64) string { return fmt.Sprintf("%.1f GB", float64(b)/(1<<30)) }

// Note remembers a deed (the newest few are kept).
func (f *Friend) Note(at time.Time, text string) {
	f.Deeds = append(f.Deeds, Deed{At: at, Text: text})
	if len(f.Deeds) > keepDeeds {
		f.Deeds = f.Deeds[len(f.Deeds)-keepDeeds:]
	}
}

func carePath() string { return filepath.Join(config.Home(), "friends.json") }

// LoadCare reads what maren knows about its friends.
func LoadCare() map[string]*Friend {
	out := map[string]*Friend{}
	if b, err := os.ReadFile(carePath()); err == nil {
		_ = json.Unmarshal(b, &out)
	}
	for k, v := range out {
		if v == nil {
			delete(out, k)
		}
	}
	return out
}

// SaveCare writes it (atomically: the console reads it while the server writes).
func SaveCare(c map[string]*Friend) error {
	if err := os.MkdirAll(config.Home(), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	tmp := carePath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, carePath())
}

// UpdateCare loads, changes and saves the care file in one go.
func UpdateCare(change func(map[string]*Friend)) {
	c := LoadCare()
	change(c)
	_ = SaveCare(c)
}

// Of returns the record of name, made when missing.
func Of(c map[string]*Friend, name string) *Friend {
	if c[name] == nil {
		c[name] = &Friend{}
	}
	return c[name]
}

// ProbeScript is one short look at a friend (POSIX sh, Linux or macOS):
// maren's version, free disk in the home, load and CPUs. It also sweeps
// what an interrupted update may have left behind (a half-copied
// maren.new, a link not yet moved), when older than half an hour.
func (h *Host) ProbeScript() string {
	return `v=$(` + h.maren() + ` --version 2>/dev/null | head -n 1); echo "version=$v"
echo "disk=$(df -Pk "$HOME" 2>/dev/null | awk 'NR==2{print $4}')"
if [ -r /proc/loadavg ]; then l=$(cut -d' ' -f1 /proc/loadavg); else l=$(sysctl -n vm.loadavg 2>/dev/null | tr -d '{}' | awk '{print $1}'); fi; echo "load=$l"
echo "cpus=$(getconf _NPROCESSORS_ONLN 2>/dev/null || nproc 2>/dev/null)"
echo "pi=$(pi --version 2>/dev/null | head -n 1)"
if k=$(` + h.maren() + ` key list --names 2>/dev/null); then echo "keys=$(echo $k)"; fi
if [ -n "$ANTHROPIC_API_KEY" ]; then echo "anthropic_env=1"; fi
if ` + h.maren() + ` oar status 2>/dev/null | grep -q '^Claude subscription login'; then echo "oar_login=1"; fi
s=$(find "$HOME/.local/bin" -maxdepth 1 \( -name maren.new \) -mmin +30 2>/dev/null)
if [ -n "$s" ]; then echo "$s" | while read -r f; do rm -f "$f"; done; echo "swept=$(echo "$s" | wc -l)"; fi
echo "probe=ok"`
}

// ParseProbe reads the output of ProbeScript. ok is false when the look
// did not finish (the output is not a probe's).
func ParseProbe(out string) (h Health, ok bool) {
	for _, line := range strings.Split(strings.ReplaceAll(out, "\x00", ""), "\n") {
		k, v, found := strings.Cut(strings.TrimSpace(line), "=")
		if !found {
			continue
		}
		v = strings.TrimSpace(v)
		switch k {
		case "version":
			h.Version = VersionOf(v)
		case "disk":
			if kb, err := strconv.ParseInt(v, 10, 64); err == nil {
				h.DiskFree = kb * 1024
			}
		case "load":
			h.Load, _ = strconv.ParseFloat(strings.ReplaceAll(v, ",", "."), 64)
		case "cpus":
			h.CPUs, _ = strconv.Atoi(v)
		case "pi":
			h.Pi, h.PiLooked = v, true
		case "keys":
			h.Keys, h.KeysLooked = strings.Fields(v), true
		case "anthropic_env":
			h.AnthropicEnv = v == "1"
		case "oar_login":
			h.OarLogin = v == "1"
		case "swept":
			h.Swept, _ = strconv.Atoi(v)
		case "probe":
			ok = v == "ok"
		}
	}
	return h, ok
}

// VersionOf takes the version from "maren version v1.2.3" (or a bare one).
func VersionOf(s string) string {
	f := strings.Fields(s)
	if len(f) == 0 {
		return ""
	}
	return f[len(f)-1]
}

// Ago is a calm "how long ago": "now", "12 min", "3 h", "2 days".
func Ago(now, t time.Time) string {
	d := now.Sub(t)
	switch {
	case t.IsZero():
		return "never"
	case d < 2*time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%d h ago", int(d.Hours()))
	}
	return fmt.Sprintf("%d days ago", int(d.Hours()/24))
}

// RecentDeeds are the deeds of all friends since t, newest first, each as
// "name: text".
func RecentDeeds(c map[string]*Friend, since time.Time) []Deed {
	var out []Deed
	for n, f := range c {
		for _, d := range f.Deeds {
			if !d.At.Before(since) {
				out = append(out, Deed{At: d.At, Text: n + ": " + d.Text})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.After(out[j].At) })
	return out
}
