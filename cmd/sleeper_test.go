package cmd

import (
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/havluma/maren/internal/testmain"
)

// sleeper starts a process that lives until the test kills it (it is not a
// maren).
func sleeper(t *testing.T) *exec.Cmd {
	t.Helper()
	self, _ := os.Executable()
	c := exec.Command(self, "-test.run=^TestSleeper$")
	c.Env = append(os.Environ(), "MAREN_TEST_SLEEP=1", testmain.WorkerEnv+"=1")
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() { _ = c.Wait(); close(ended) }()
	t.Cleanup(func() { _ = c.Process.Kill(); <-ended })
	return c
}

func TestSleeper(t *testing.T) {
	if os.Getenv("MAREN_TEST_SLEEP") == "" {
		t.Skip("a helper process for other tests")
	}
	time.Sleep(time.Minute)
}
