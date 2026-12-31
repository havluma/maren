//go:build !windows

// Package proc checks whether processes are alive.
package proc

import (
	"errors"
	"os"
	"strconv"
	"syscall"
	"time"
)

// Alive reports whether a process with this pid is running.
func Alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	err = p.Signal(syscall.Signal(0))
	return err == nil || errors.Is(err, syscall.EPERM)
}

// StartTime returns when a process was created (zero if unknown; Linux only).
func StartTime(pid int) time.Time {
	if st, err := os.Stat("/proc/" + strconv.Itoa(pid)); err == nil {
		return st.ModTime()
	}
	return time.Time{}
}
