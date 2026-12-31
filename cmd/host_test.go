package cmd

import (
	"errors"
	"strings"
	"testing"

	"github.com/havluma/maren/internal/hosts"
	"github.com/havluma/maren/internal/name"
)

func TestHostProblem(t *testing.T) {
	t.Setenv("MAREN_HOME", t.TempDir()) // the hints say the name of a fresh home: maren
	name.Forget()
	t.Cleanup(name.Forget)
	h := &hosts.Host{Name: "box", Type: "ssh"}
	for stderr, want := range map[string]string{
		"Host key verification failed.\r\n":                                    "by hand",
		"user@1.2.3.4: Permission denied (publickey,password).":                "key login",
		"ssh: connect to host 1.2.3.4 port 22: Connection timed out":           "network",
		"bash: line 1: /home/user/.local/bin/maren: No such file or directory": "maren friend setup box",
	} {
		if got := hostProblem(h, stderr, errors.New("exit status 255")).Error(); !strings.Contains(got, want) {
			t.Errorf("%q -> %q, want %q", stderr, got, want)
		}
	}
}

