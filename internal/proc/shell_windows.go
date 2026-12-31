//go:build windows

package proc

import (
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// ShellCommand runs a command line through the configured shell. For
// cmd.exe the line is passed verbatim (cmd /S /C "line"), because Go's
// standard argument quoting (\") is not understood by cmd.exe.
func ShellCommand(shell []string, line string) *exec.Cmd {
	base := strings.ToLower(filepath.Base(shell[0]))
	if base == "cmd" || base == "cmd.exe" {
		path, err := exec.LookPath(shell[0])
		if err != nil {
			path = "cmd.exe"
		}
		c := exec.Command(path)
		c.SysProcAttr = &syscall.SysProcAttr{CmdLine: `"` + path + `" /S /C "` + line + `"`}
		return c
	}
	return exec.Command(shell[0], append(append([]string{}, shell[1:]...), line)...)
}
