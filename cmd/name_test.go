package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/havluma/maren/internal/name"
)

func helpOf(t *testing.T, args ...string) string {
	t.Helper()
	var buf bytes.Buffer
	rootCmd.SetOut(&buf)
	defer rootCmd.SetOut(nil)
	c, rest, err := rootCmd.Find(args)
	if err != nil {
		t.Fatal(err)
	}
	c.HelpFunc()(c, rest)
	return buf.String()
}

// A new name changes what help and the agents read; the commands stay.
func TestNameChangesWhatYouRead(t *testing.T) {
	t.Setenv("MAREN_HOME", t.TempDir())
	name.Forget()
	t.Cleanup(name.Forget)

	if h := helpOf(t); !strings.Contains(h, "maren is the sea") { // a fresh home says maren (#26)
		t.Fatalf("help as maren:\n%s", h)
	}
	if _, err := name.Dive("kraken", "it grew arms", time.Now()); err != nil {
		t.Fatal(err)
	}
	h := helpOf(t)
	if !strings.Contains(h, "kraken is the sea") || strings.Contains(h, "maren is the sea") {
		t.Fatalf("help as kraken:\n%s", h)
	}
	if h := helpOf(t, "tide"); !strings.Contains(h, `the "maren" repo`) || !strings.Contains(h, "kraken tide --now") {
		t.Errorf("tide help:\n%s", h)
	}

	// Every old command still resolves as it did.
	for _, args := range [][]string{{"list"}, {"console"}, {"c"}} {
		if c, _, err := rootCmd.Find(args); err != nil || c == rootCmd {
			t.Errorf("command %v: %v", args, err)
		}
	}
}

func freshName(t *testing.T) {
	t.Helper()
	t.Setenv("MAREN_HOME", t.TempDir())
	name.Forget()
	t.Cleanup(name.Forget)
}

// The README says the program's name: its title is the binary's.
func TestReadmeSaysTheName(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(b), "\n")
	if strings.TrimRight(lines[0], "\r") != "# "+name.Binary {
		t.Errorf("README title %q, want %q", lines[0], "# "+name.Binary)
	}
}
