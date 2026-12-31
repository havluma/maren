//go:build !windows

package proc

import (
	"bytes"
	"errors"
	"os"
	"strconv"
	"syscall"
	"time"
)

// EndTree ends a process started with Detach and everything in its process
// group (e.g. an agent it runs): SIGTERM first, and SIGKILL for what is
// still there after grace. It returns once the process itself has exited
// (or after grace plus a second at most).
func EndTree(pid int, grace time.Duration) error {
	if pid <= 0 {
		return errors.New("no process")
	}
	if err := syscall.Kill(-pid, syscall.SIGTERM); err != nil {
		_ = syscall.Kill(pid, syscall.SIGTERM) // not a group leader
	}
	if waitGone(pid, grace) && !groupAlive(pid) {
		return nil
	}
	_ = syscall.Kill(-pid, syscall.SIGKILL) // the rest of the group, too
	_ = syscall.Kill(pid, syscall.SIGKILL)
	if !waitGone(pid, time.Second) {
		return errors.New("process " + strconv.Itoa(pid) + " did not end")
	}
	return nil
}

// waitGone waits until pid has exited (a zombie has).
func waitGone(pid int, d time.Duration) bool {
	deadline := time.Now().Add(d)
	for {
		if !running(pid) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// groupAlive reports whether any process is left in the process group.
func groupAlive(pgid int) bool {
	err := syscall.Kill(-pgid, syscall.Signal(0))
	return err == nil || errors.Is(err, syscall.EPERM)
}

// running is Alive without zombies: a process that exited but was not
// waited for yet (Linux: state Z in /proc) has ended.
func running(pid int) bool {
	if !Alive(pid) {
		return false
	}
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return true // no /proc (macOS): Alive is what we know
	}
	if i := bytes.LastIndexByte(b, ')'); i >= 0 && i+2 < len(b) {
		return b[i+2] != 'Z' && b[i+2] != 'X'
	}
	return true
}
