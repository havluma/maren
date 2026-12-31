package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/havluma/maren/internal/hosts/hoststest"
	"github.com/havluma/maren/internal/testmain"
)

// TestMain lets the test binary stand in for ssh, an agent and maren
// itself, keeps the tests away from the real GitHub and runs the tests
// side by side, each in a process and home of its own (testmain.Split, which
// also keeps git quick).
func TestMain(m *testing.M) {
	hoststest.Run() // the test binary may stand in for ssh
	// never the machine's own secret store: keys only in the test home
	_ = os.Setenv("MAREN_KEYRING", "file")
	// never this machine's Claude login for the oar (maren oar login); the
	// processes the tests start inherit it
	if os.Getenv("OAR_AUTH_FILE") == "" {
		if dir, err := os.MkdirTemp("", "oar-auth"); err == nil {
			_ = os.Setenv("OAR_AUTH_FILE", filepath.Join(dir, "auth.json"))
		}
	}
	os.Exit(testmain.Split(m))
}
