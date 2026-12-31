//go:build windows

package proc

import (
	"os/exec"
	"syscall"
)

// Detach makes cmd run independently of the current console: it gets its own
// hidden console (so console-based programs such as .NET apps still write
// their output to redirected handles) in a new process group. It keeps any
// SysProcAttr already set (e.g. the verbatim CmdLine from ShellCommand).
func Detach(cmd *exec.Cmd) {
	const createNoWindow = 0x08000000
	const createNewProcessGroup = 0x00000200
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= createNoWindow | createNewProcessGroup
	cmd.SysProcAttr.HideWindow = true
}
