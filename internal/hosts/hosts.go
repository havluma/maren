// Package hosts runs maren on other machines: WSL distributions (from
// Windows) and SSH hosts (for example over a WireGuard network). The local
// maren forwards commands to the remote maren and merges session lists.
package hosts

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/havluma/maren/internal/config"
	"github.com/havluma/maren/internal/name"
)

// Host is a machine (or WSL distribution) running maren: a friend, open
// water next to our sea (see care.go). Code and hosts.toml keep the word host.
type Host struct {
	Name      string   `toml:"-"`
	Type      string   `toml:"type"`             // wsl | ssh | api
	Distro    string   `toml:"distro,omitempty"` // wsl
	Target    string   `toml:"target,omitempty"` // ssh: user@host or an ssh config alias (the first address)
	Also      []string `toml:"also,omitempty"`   // ssh: more addresses, tried in order after target (see route.go)
	Port      int      `toml:"port,omitempty"`   // ssh
	MarenPath string   `toml:"maren,omitempty"`  // maren command on the host
	Shell     string   `toml:"shell,omitempty"`  // login shell used to run maren (default bash)
	// Unsafe: maren never places an island there by itself (island_place);
	// --friend <name> still works when the captain asks for it.
	Unsafe bool `toml:"unsafe,omitempty"`
}

type file struct {
	Hosts map[string]*Host `toml:"hosts"`
}

func path() string { return filepath.Join(config.Home(), "hosts.toml") }

// Repo is where maren's releases are published (GitHub keeps redirects from
// the old havluma/maren).
const Repo = "havluma/maren"

var nameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*[a-z0-9]$`)

// ValidName checks a host name (at least two characters so that Windows
// drive letters like C: are never mistaken for hosts).
func ValidName(n string) error {
	if !nameRe.MatchString(n) {
		return fmt.Errorf("invalid host name %q: use lowercase letters, digits and '-', at least 2 characters", n)
	}
	return nil
}

// Load reads ~/.maren/hosts.toml.
func Load() (map[string]*Host, error) {
	var f file
	if _, err := toml.DecodeFile(path(), &f); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("reading %s: %w", path(), err)
	}
	if f.Hosts == nil {
		f.Hosts = map[string]*Host{}
	}
	for n, h := range f.Hosts {
		h.Name = n
	}
	return f.Hosts, nil
}

// Save writes ~/.maren/hosts.toml.
func Save(hs map[string]*Host) error {
	if err := os.MkdirAll(config.Home(), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path(), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600) // may contain tokens
	if err != nil {
		return err
	}
	defer f.Close()
	n := name.Current()
	fmt.Fprintf(f, "# Friends (hosts) managed by '%s friend add/rm'. See '%s help friend'.\n", n, n)
	return toml.NewEncoder(f).Encode(file{Hosts: hs})
}

// Names returns sorted host names.
func Names(hs map[string]*Host) []string {
	out := make([]string, 0, len(hs))
	for n := range hs {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// Quote quotes s for a POSIX shell.
func Quote(s string) string {
	if s != "" && strings.IndexFunc(s, func(r rune) bool {
		return !(r == '-' || r == '_' || r == '.' || r == '/' || r == ',' || r == ':' || r == '=' || r == '@' ||
			(r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9'))
	}) < 0 {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func (h *Host) maren() string {
	if h.MarenPath != "" {
		return h.MarenPath
	}
	return "~/.local/bin/maren"
}

func (h *Host) shell() string {
	if h.Shell != "" {
		return h.Shell
	}
	return "bash"
}

// Script returns a command that runs a shell script on the host in a login
// shell (so PATH includes the user's tools). tty requests a terminal.
func (h *Host) Script(script string, tty bool) (*exec.Cmd, error) {
	// A login shell does not read ~/.bashrc (where installers such as pi's
	// add their folder), so the usual user tool folders are added here.
	script = UserPathPrefix + script
	switch h.Type {
	case "wsl":
		args := []string{}
		if h.Distro != "" {
			args = append(args, "-d", h.Distro)
		}
		args = append(args, "--cd", "~", "-e", h.shell(), "-lc", script)
		return exec.Command("wsl.exe", args...), nil
	case "ssh":
		var args []string
		if tty {
			args = append(args, "-t")
		} else {
			args = append(args, "-o", "BatchMode=yes", "-o", "ConnectTimeout=15")
		}
		if h.Port > 0 {
			args = append(args, "-p", strconv.Itoa(h.Port))
		}
		args = append(args, h.Address(), h.shell()+" -lc "+Quote(script))
		return exec.Command(SSH, args...), nil
	}
	return nil, fmt.Errorf("host %s: unknown type %q (use wsl or ssh)", h.Name, h.Type)
}

// UserPathPrefix puts the usual per-user tool folders on PATH in a script.
const UserPathPrefix = `for d in "$HOME/.pi/agent/bin" "$HOME/.local/bin" "$HOME/.npm-global/bin" "$HOME/bin"; do [ -d "$d" ] && case ":$PATH:" in *":$d:"*) ;; *) PATH="$d:$PATH";; esac; done; export PATH; `

// MarenCmd returns a command running maren with args on the host.
func (h *Host) MarenCmd(args []string, tty bool) (*exec.Cmd, error) {
	parts := []string{h.maren()}
	for _, a := range args {
		parts = append(parts, Quote(a))
	}
	return h.Script(strings.Join(parts, " "), tty)
}

// Describe returns a short description, e.g. "wsl Ubuntu".
func (h *Host) Describe() string {
	switch h.Type {
	case "wsl":
		d := h.Distro
		if d == "" {
			d = "(default distro)"
		}
		return "wsl " + d
	case "ssh":
		t := h.Target
		if h.Port > 0 {
			t += ":" + strconv.Itoa(h.Port)
		}
		if n := len(h.Addresses()); n > 1 {
			t += fmt.Sprintf(" (+%d more)", n-1)
		}
		return "ssh " + t
	}
	return h.Type
}

// InstallScript downloads a release into ~/.local/bin/maren on the host.
func InstallScript(version string) string {
	v := strings.TrimPrefix(version, "v")
	return `set -e
case "$(uname -m)" in x86_64|amd64) a=amd64;; aarch64|arm64) a=arm64;; *) echo "unsupported arch $(uname -m)"; exit 1;; esac
os=$(uname -s | tr '[:upper:]' '[:lower:]')
mkdir -p ~/.local/bin
tmp=$(mktemp -d)
url="https://github.com/` + Repo + `/releases/download/v` + v + `/maren_` + v + `_${os}_${a}.tar.gz"
echo "downloading $url"
if curl -fsSL "$url" | tar xz -C "$tmp" maren 2>/dev/null; then
  cp "$tmp/maren" ~/.local/bin/maren.new && chmod +x ~/.local/bin/maren.new && mv -f ~/.local/bin/maren.new ~/.local/bin/maren || { rm -rf "$tmp" ~/.local/bin/maren.new; echo "could not put maren in ~/.local/bin"; exit 1; }
  rm -rf "$tmp"
  exec ~/.local/bin/maren --version
fi
rm -rf "$tmp"
echo "no release archive found for v` + v + `"
exit 1`
}

// SplitRef splits "host:ref" when host is known.
func SplitRef(s string, hs map[string]*Host) (host, ref string, ok bool) {
	h, r, found := strings.Cut(s, ":")
	if !found || r == "" {
		return "", s, false
	}
	if _, known := hs[h]; !known {
		return "", s, false
	}
	return h, r, true
}
