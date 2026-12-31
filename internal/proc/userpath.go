package proc

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// AddUserPaths puts the usual per-user tool folders (where installers like
// pi's put their programs) on PATH if they exist, so maren finds the agent
// even when started without the user's interactive shell setup (over ssh,
// from systemd). Not needed on Windows.
func AddUserPaths() {
	if runtime.GOOS == "windows" {
		return
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	path := os.Getenv("PATH")
	have := map[string]bool{}
	for _, p := range filepath.SplitList(path) {
		have[p] = true
	}
	var add []string
	for _, d := range []string{".pi/agent/bin", ".local/bin", ".npm-global/bin", "bin"} {
		full := filepath.Join(home, d)
		if st, err := os.Stat(full); err == nil && st.IsDir() && !have[full] {
			add = append(add, full)
		}
	}
	if len(add) > 0 {
		_ = os.Setenv("PATH", strings.Join(append(add, path), string(os.PathListSeparator)))
	}
}
