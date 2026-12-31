//go:build windows

package proc

import (
	"os/exec"
	"syscall"
)

// NewConsole makes cmd start in a console window of its own (a console
// program started from a program without one, such as the ferry).
func NewConsole(cmd *exec.Cmd) {
	const createNewConsole = 0x00000010
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= createNewConsole
}
