//go:build !windows

package proc

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// Named returns the pids of running processes whose program is one of
// names (any case), except this process. Linux reads /proc (only this
// user's processes); elsewhere ps -U.
func Named(names ...string) ([]int, error) {
	if entries, err := os.ReadDir("/proc"); err == nil {
		var out []int
		for _, e := range entries {
			pid, err := strconv.Atoi(e.Name())
			if err != nil || pid == selfPID {
				continue
			}
			if fi, err := os.Stat(filepath.Join("/proc", e.Name())); err != nil || !ownedByMe(fi) {
				continue // another user's maren uses another home
			}
			exe := ""
			if l, err := os.Readlink(filepath.Join("/proc", e.Name(), "exe")); err == nil {
				exe = filepath.Base(strings.TrimSuffix(l, " (deleted)"))
			} else if b, err := os.ReadFile(filepath.Join("/proc", e.Name(), "comm")); err == nil {
				exe = strings.TrimSpace(string(b))
			}
			if matchName(strings.ToLower(exe), names) {
				out = append(out, pid)
			}
		}
		return out, nil
	}
	b, err := exec.Command("ps", "-U", strconv.Itoa(os.Getuid()), "-o", "pid=", "-o", "comm=").Output()
	if err != nil {
		return nil, err
	}
	var out []int
	for _, line := range strings.Split(string(b), "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		pid, err := strconv.Atoi(f[0])
		if err != nil || pid == selfPID {
			continue
		}
		if matchName(strings.ToLower(filepath.Base(strings.Join(f[1:], " "))), names) {
			out = append(out, pid)
		}
	}
	return out, nil
}

func ownedByMe(fi os.FileInfo) bool {
	st, ok := fi.Sys().(*syscall.Stat_t)
	return !ok || int(st.Uid) == os.Getuid()
}
