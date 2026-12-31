//go:build !windows

package proc

import "os/exec"

// NewConsole: outside Windows a program cannot open a terminal by itself;
// cmd only runs on its own (see Detach).
func NewConsole(cmd *exec.Cmd) { Detach(cmd) }
