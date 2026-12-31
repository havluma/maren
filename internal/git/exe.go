package git

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// On Windows "git" on PATH is mostly Git for Windows' launcher
// (Git\cmd\git.exe), which only starts the real git
// (Git\mingw64\bin\git.exe): two processes for each question. maren starts
// the real one directly, with the environment the launcher would give it
// (#262); without one it runs "git" as before.

var exe struct {
	once  sync.Once
	path  string // the git to run
	path0 string // PATH entries the launcher puts first ("" when none)
}

// Exe is the git program maren runs.
func Exe() string {
	exe.once.Do(func() {
		exe.path = "git"
		if runtime.GOOS != "windows" {
			return
		}
		found, err := exec.LookPath("git")
		if err != nil {
			return
		}
		if real, pre, ok := realGit(found); ok {
			exe.path, exe.path0 = real, pre
		}
	})
	return exe.path
}

// realGit is the real git beside Git for Windows' launcher at launcher
// (<top>\cmd\git.exe -> <top>\<mingw64|clangarm64|mingw32>\bin\git.exe),
// with the PATH entries the launcher adds.
func realGit(launcher string) (real, pre string, ok bool) {
	dir := filepath.Dir(launcher)
	if !strings.EqualFold(filepath.Base(dir), "cmd") {
		return "", "", false
	}
	top := filepath.Dir(dir)
	for _, sys := range []string{"mingw64", "clangarm64", "mingw32"} {
		bin := filepath.Join(top, sys, "bin")
		p := filepath.Join(bin, "git.exe")
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, bin + string(os.PathListSeparator) + filepath.Join(top, "usr", "bin"), true
		}
	}
	return "", "", false
}

// waitDelay is how long a stopped git's output is waited for.
const waitDelay = 5 * time.Second

// Command is git with args, run in the way Exe says.
func Command(ctx context.Context, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, Exe(), args...)
	// a child git started (ssh, a credential helper) may hold its output
	// open after it is stopped: Wait gives up on it after WaitDelay
	c.WaitDelay = waitDelay
	if exe.path0 != "" {
		c.Env = launcherEnv(os.Environ(), exe.path0)
	}
	return c
}

// launcherEnv is env as Git for Windows' launcher passes it to git: its
// bin folders first on PATH, MSYSTEM and PLINK_PROTOCOL set when unset.
func launcherEnv(env []string, pre string) []string {
	out := make([]string, 0, len(env)+3)
	msys, plink, path := false, false, false
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		switch strings.ToUpper(k) {
		case "PATH":
			if path {
				continue // one PATH (Windows may list Path and PATH)
			}
			path = true
			kv = k + "=" + pre + string(os.PathListSeparator) + v
		case "MSYSTEM":
			msys = true
		case "PLINK_PROTOCOL":
			plink = true
		}
		out = append(out, kv)
	}
	if !path {
		out = append(out, "PATH="+pre)
	}
	if !msys {
		first, _, _ := strings.Cut(pre, string(os.PathListSeparator))
		out = append(out, "MSYSTEM="+strings.ToUpper(filepath.Base(filepath.Dir(first))))
	}
	if !plink {
		out = append(out, "PLINK_PROTOCOL=ssh")
	}
	return out
}
