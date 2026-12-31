//go:build !windows

package proc

import (
	"os/exec"
	"runtime"
	"syscall"
)

// KillTree stops a process and its process group (Detach starts a new one).
func KillTree(pid int) error {
	if err := syscall.Kill(-pid, syscall.SIGTERM); err != nil {
		return syscall.Kill(pid, syscall.SIGKILL)
	}
	return nil
}

// OpenURL opens a URL in the default browser.
func OpenURL(url string) error {
	if runtime.GOOS == "darwin" {
		return exec.Command("open", url).Start()
	}
	return exec.Command("xdg-open", url).Start()
}
