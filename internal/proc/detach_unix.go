//go:build !windows

package proc

import (
	"os/exec"
	"syscall"
)

// Detach makes cmd run independently of the current terminal session. It
// keeps any SysProcAttr already set.
func Detach(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setsid = true
}
