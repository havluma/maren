package cmd

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/havluma/vessel"
	"github.com/spf13/cobra"

	"github.com/havluma/maren/internal/config"
	"github.com/havluma/maren/internal/keys"
	"github.com/havluma/maren/internal/proc"
)

// Every vessel is a process of its own (`vessel live <folder>`; the harbor's
// `vessel live <folder> <maren> vessel-turn harbor`):
// started once, at its first message (or maren live), detached (no window, its own process
// group, its starter gone at once), and it watches its inbox itself; a say only writes the
// inbox. Its lock (run/live.lock) holds its pid: that is how maren knows it lives. Its end
// (run/live.stop) comes after its current turn.

// livePid is the pid of the live process of n (0: it does not live).
func livePid(n string) int {
	b, err := os.ReadFile(filepath.Join(repoVesselRunDir(n), "live.lock"))
	if err != nil {
		return 0
	}
	if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && lockOwnerAlive(filepath.Join(repoVesselRunDir(n), "live.lock"), pid) {
		return pid
	}
	return 0
}

// lockOwnerAlive reports whether pid, read from the lock file at path, still
// lives and is the lock's owner (not a process that reused its pid later).
func lockOwnerAlive(path string, pid int) bool {
	st, err := os.Stat(path)
	if err != nil {
		return proc.Alive(pid)
	}
	return proc.AliveSince(pid, st.ModTime())
}

// startLive starts n as a live vessel; its pid. Tests replace it.
var startLive = func(n string) (int, error) {
	dir := vesselDir(n)
	if n == roleHarbor {
		dir = harborDir()
	}
	if dir == "" || !sameDir(filepath.Dir(repoVesselRunDir(n)), dir) {
		return 0, errorf("%q is not a vessel that can live on its own (a folder vessel in %s)", n, vesselsDir())
	}
	pid, err := startVesselProcess(n, dir, "live", dir)
	if err != nil {
		return 0, err
	}
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		if livePid(n) == pid {
			return pid, nil
		}
		if !proc.Alive(pid) {
			break
		}
	}
	return 0, fmt.Errorf("it did not come alive (its log: %s)", vesselRunLog(n))
}

// startVesselProcess starts the vessel command with args for the vessel n, detached (it
// lives on after maren), its output at the end of <home>/vessel-runs/<n>.log; its pid.
// mcpDir: the folder of the vessel whose [[mcp]] keys it gets ("": none, see liveEnv).
func startVesselProcess(n, mcpDir string, args ...string) (int, error) {
	bin := vesselBin()
	if bin == "" {
		return 0, errors.New(say("the vessel command is not installed beside maren: it comes with the next tide (maren tide)"))
	}
	logPath := vesselRunLog(n)
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return 0, err
	}
	logf, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return 0, err
	}
	defer logf.Close()
	c := exec.Command(bin, args...)
	c.Dir, c.Env, c.Stdout, c.Stderr = config.Home(), liveEnv(mcpDir), logf, logf // never in its folder: Windows could not move it
	proc.Detach(c)
	if err := c.Start(); err != nil {
		return 0, err
	}
	pid := c.Process.Pid
	_ = c.Process.Release() // not waited for
	return pid, nil
}

// liveEnv is this process's environment without what belongs to its starter (a deckhand,
// the console): the vessel lives as itself. The vessel in dir ("": none) gets its [[mcp]]
// header env from the keyring (see mcpKeyEnv).
func liveEnv(dir string) []string {
	var env []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		switch strings.ToUpper(k) {
		case "MAREN_CHORE", "MAREN_TUI", "MAREN_IN_CONSOLE", "MAREN_SESSION", "VESSEL_MAX_TOKENS", strings.ToUpper(lookingEnv):
			continue
		}
		env = append(env, kv)
	}
	env = append(env, mcpKeyEnv(dir)...)
	g, _ := config.LoadGlobal() // its children's token limit: chore_max_tokens (-1: none)
	return append(env, "NO_COLOR=1", "VESSEL_HARBOR="+filepath.Dir(repoVesselRunDir(roleHarbor)), "VESSEL_SEA="+vesselsDir(), "VESSEL_MAX_TOKENS="+strconv.Itoa(g.ChoreTokens()))
}

// mcpKeyEnv is N=value for each header env name N of the [[mcp]] of the vessel in dir that
// the env lacks, its value the keyring's key n-a-m-e (GUIDE_HARBOR: guide-harbor), read
// only when config.toml's [mcp_keys] lists that key for the vessel (mcpVesselName): the
// vessel writes its own vessel.toml, so it could name any key and its own URL.
// A key not listed or the keyring lacks adds nothing (its name goes to console.log); a value
// is never shown.
func mcpKeyEnv(dir string) []string {
	if dir == "" {
		return nil
	}
	m, _ := vessel.Read(dir)
	var allowed []string
	if g, err := config.LoadGlobal(); err == nil {
		if n := mcpVesselName(dir); n != "" {
			allowed = g.MCPKeys[n]
		}
	}
	var env []string
	seen := map[string]bool{}
	for _, s := range m.MCP {
		for _, n := range s.Headers {
			if _, set := os.LookupEnv(n); set || n == "" || seen[n] {
				continue
			}
			seen[n] = true
			key := strings.ToLower(strings.ReplaceAll(n, "_", "-"))
			if !slices.Contains(allowed, key) {
				deckLog("mcp header env " + n + ": not in [mcp_keys] for this vessel")
			} else if v, err := keys.Default.Get(key); err == nil {
				env = append(env, n+"="+v)
			} else {
				deckLog("mcp header env " + n + ": not in the keyring")
			}
		}
	}
	return env
}

// mcpVesselName is the name [mcp_keys] knows the vessel in dir by, from where it lives (never
// from its vessel.toml): "harbor" for the harbor's folder, n for <home>/vessels/<n>; "" for
// any other folder.
func mcpVesselName(dir string) string {
	dir = filepath.Clean(dir)
	if dir == filepath.Clean(harborDir()) {
		return roleHarbor
	}
	if n := filepath.Base(dir); filepath.Dir(dir) == filepath.Clean(vesselsDir()) && vesselHome(n) == dir {
		return n
	}
	return ""
}

// endLive asks the live process of n to end after its turn.
func endLive(n string) error {
	if livePid(n) == 0 {
		return nil
	}
	return os.WriteFile(filepath.Join(repoVesselRunDir(n), "live.stop"), nil, 0o644)
}

var liveOff bool

var liveCmd = &cobra.Command{
	Use:   "live <vessel> [--off]",
	Short: "Start a vessel's own process now (its first message does it too); --off: end it after its turn",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		n := args[0]
		pid := livePid(n)
		switch {
		case liveOff && pid == 0:
			info("%s does not live", n)
		case liveOff:
			info("asked %s (pid %d) to end after its turn", n, pid)
			return endLive(n)
		case pid > 0:
			info("%s lives already (pid %d)", n, pid)
		default:
			pid, err := startLive(n)
			if err != nil {
				return err
			}
			info("%s lives (pid %d)", n, pid)
		}
		return nil
	},
}

func init() {
	liveCmd.Flags().BoolVar(&liveOff, "off", false, "ask the live vessel to end")
	rootCmd.AddCommand(liveCmd)
}
