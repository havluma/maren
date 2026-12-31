//go:build !windows

package proc

import (
	"os/exec"
	"testing"
	"time"
)

// EndTree ends a detached process and its group, also children that
// ignore SIGTERM (they get SIGKILL after the grace time).
func TestEndTreeEndsTheGroup(t *testing.T) {
	c := exec.Command("sh", "-c", `trap "" TERM; sleep 30 & echo $! ; wait`)
	Detach(c)
	out, err := c.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { _ = c.Wait() }() // reaped, as a parent should
	var child int
	buf := make([]byte, 32)
	n, _ := out.Read(buf)
	for _, b := range buf[:n] {
		if b >= '0' && b <= '9' {
			child = child*10 + int(b-'0')
		}
	}
	if child == 0 {
		t.Fatal("no child pid")
	}
	start := time.Now()
	if err := EndTree(c.Process.Pid, 300*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 3*time.Second {
		t.Errorf("took %v", time.Since(start))
	}
	deadline := time.Now().Add(3 * time.Second)
	for running(child) && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if running(child) {
		t.Errorf("the child (pid %d) still runs", child)
	}
}
