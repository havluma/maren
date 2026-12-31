package config

import (
	"os"
	"path/filepath"
	"testing"
)

// A test that leaves MAREN_HOME empty must not reach the real home: Home
// panics instead (a renamed variable once let tests write real islands).
func TestHomeGuardStopsRealHome(t *testing.T) {
	real := filepath.Dir(filepath.Clean(os.TempDir())) // a user home outside the temp folder
	t.Setenv("USERPROFILE", real)
	t.Setenv("HOME", real)
	t.Setenv(HomeEnvVar, "")
	defer func() {
		if recover() == nil {
			t.Fatal("Home did not stop a test from using the real home")
		}
	}()
	_ = Home()
}

func TestHomeGuardAllowsTempUserHome(t *testing.T) {
	uh := t.TempDir()
	t.Setenv("USERPROFILE", uh)
	t.Setenv("HOME", uh)
	t.Setenv(HomeEnvVar, "")
	if Home() == "" {
		t.Fatal("empty home")
	}
}
