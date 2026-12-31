//go:build windows

package proc

import (
	"errors"
	"strconv"
	"time"
)

// EndTree ends a process and all its children (taskkill /T /F) and waits
// up to grace plus a second for the process itself to exit.
func EndTree(pid int, grace time.Duration) error {
	if pid <= 0 {
		return errors.New("no process")
	}
	_ = KillTree(pid)
	deadline := time.Now().Add(grace + time.Second)
	for Alive(pid) {
		if time.Now().After(deadline) {
			return errors.New("process " + strconv.Itoa(pid) + " did not end")
		}
		time.Sleep(50 * time.Millisecond)
	}
	return nil
}
