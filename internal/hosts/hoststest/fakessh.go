// Package hoststest is a fake ssh for tests: the test binary stands in for
// ssh (hosts.SSH), answering for some addresses and not for others.
package hoststest

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/havluma/maren/internal/hosts"
)

const envOn = "MAREN_FAKE_SSH"

// Run acts as ssh when the test binary was started as the fake (call it
// first in TestMain); otherwise it returns.
func Run() {
	if os.Getenv(envOn) != "1" {
		return
	}
	args := os.Args[1:]
	target, cmd := "", ""
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "-o" || a == "-p" || a == "-P":
			i++
		case strings.HasPrefix(a, "-"):
		default:
			target, cmd = a, strings.Join(args[i+1:], " ")
			i = len(args)
		}
	}
	if f, err := os.OpenFile(os.Getenv("MAREN_FAKE_SSH_LOG"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
		fmt.Fprintf(f, "%s %s\n", target, strings.Fields(cmd + " ?")[0])
		f.Close()
	}
	for _, d := range strings.Split(os.Getenv("MAREN_FAKE_SSH_DOWN"), ",") {
		if d != "" && d == target {
			why := os.Getenv("MAREN_FAKE_SSH_WHY")
			if why == "" {
				why = "Connection timed out"
			}
			fmt.Fprintf(os.Stderr, "ssh: connect to host %s port 22: %s\n", target, why)
			os.Exit(255)
		}
	}
	if cmd != "true" {
		fmt.Print(os.Getenv("MAREN_FAKE_SSH_OUT"))
	}
	os.Exit(0)
}

// Fake is a fake ssh in a test.
type Fake struct{ log string }

// New makes the test binary the ssh of this test; out is what a command
// prints on an address that answers, down are the addresses that do not.
func New(t *testing.T, out string, down ...string) *Fake {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	f := &Fake{log: t.TempDir() + string(os.PathSeparator) + "ssh.log"}
	old := hosts.SSH
	hosts.SSH = exe
	oldOff := hosts.Offline
	hosts.Offline = func() bool { return false } // this machine is online, unless a test says not
	t.Cleanup(func() { hosts.SSH, hosts.Offline = old, oldOff })
	t.Setenv(envOn, "1")
	t.Setenv("MAREN_FAKE_SSH_LOG", f.log)
	t.Setenv("MAREN_FAKE_SSH_OUT", out)
	t.Setenv("MAREN_FAKE_SSH_DOWN", "")
	t.Setenv("MAREN_FAKE_SSH_WHY", "")
	f.Down(down...)
	return f
}

// Down sets the addresses that do not answer.
func (f *Fake) Down(addrs ...string) { _ = os.Setenv("MAREN_FAKE_SSH_DOWN", strings.Join(addrs, ",")) }

// Why sets what ssh says when an address does not answer (default
// "Connection timed out"), e.g. "Network is unreachable".
func (f *Fake) Why(msg string) { _ = os.Setenv("MAREN_FAKE_SSH_WHY", msg) }

// Calls are the calls so far, each "address command" (command: its first
// word; "true" is a try of the address).
func (f *Fake) Calls() []string {
	b, _ := os.ReadFile(f.log)
	if s := strings.TrimSpace(string(b)); s != "" {
		return strings.Split(s, "\n")
	}
	return nil
}

// Reset forgets the calls so far.
func (f *Fake) Reset() { _ = os.Remove(f.log) }
