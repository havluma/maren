package cmd

import "testing"

// sagaHome is a fresh maren home for a test.
func sagaHome(t *testing.T) string {
	t.Helper()
	h := t.TempDir()
	t.Setenv("MAREN_HOME", h)
	t.Setenv("MAREN_ORIGIN", "")
	return h
}
