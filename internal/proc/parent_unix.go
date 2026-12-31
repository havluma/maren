//go:build !windows

package proc

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// Parents maps every running process to its parent and its program name
// (from /proc; empty where there is none).
func Parents() (parent map[int]int, exe map[int]string) {
	parent, exe = map[int]int{}, map[int]string{}
	dirs, _ := filepath.Glob("/proc/[0-9]*/stat")
	for _, d := range dirs {
		b, err := os.ReadFile(d)
		if err != nil {
			continue
		}
		s := string(b)
		open, close := strings.IndexByte(s, '('), strings.LastIndexByte(s, ')')
		if open < 0 || close < open {
			continue
		}
		pid, _ := strconv.Atoi(strings.TrimSpace(s[:open]))
		f := strings.Fields(s[close+1:])
		if len(f) < 2 {
			continue
		}
		ppid, _ := strconv.Atoi(f[1])
		parent[pid], exe[pid] = ppid, strings.ToLower(s[open+1:close])
	}
	return parent, exe
}

// Hold stops a process from running without ending it.
func Hold(pid int) error { return syscall.Kill(pid, syscall.SIGSTOP) }
