package proc

import "time"

// AliveSince reports whether pid is alive and could own a lock written at
// since: a process created after since (2s slack) reused the pid and is not
// its owner. An unknown start time counts as the owner.
func AliveSince(pid int, since time.Time) bool {
	if !Alive(pid) {
		return false
	}
	st := StartTime(pid)
	return st.IsZero() || !st.After(since.Add(2*time.Second))
}

// Same reports whether pid is still the process that was started at start:
// alive, and (when both times are known) created at the same moment. This
// guards against a reused PID after a reboot.
func Same(pid int, start time.Time) bool {
	if !Alive(pid) {
		return false
	}
	if start.IsZero() {
		return true
	}
	now := StartTime(pid)
	if now.IsZero() {
		return true
	}
	d := now.Sub(start)
	return d < 2*time.Second && d > -2*time.Second
}
