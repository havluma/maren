//go:build !windows

package proc

import "os/exec"

// ShellCommand runs a command line through the configured shell.
func ShellCommand(shell []string, line string) *exec.Cmd {
	return exec.Command(shell[0], append(append([]string{}, shell[1:]...), line)...)
}
