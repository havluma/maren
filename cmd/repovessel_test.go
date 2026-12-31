package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A vessel's running turn is a live block in the console's stream,
// under its own name.
func TestRepoVesselLive(t *testing.T) {
	t.Setenv("MAREN_HOME", t.TempDir())
	_ = os.MkdirAll(repoVesselRunDir("shop-api"), 0o755)
	_ = os.WriteFile(filepath.Join(repoVesselRunDir("gone"), "x"), nil, 0o644)
	if got := repoVesselLive(); len(got) != 0 {
		t.Fatalf("no turn runs, got %+v", got)
	}
	release, ok := holdRepoVessel("shop-api")
	if !ok {
		t.Fatal("no lock")
	}
	defer release()
	_ = os.WriteFile(repoVesselTurnLog("shop-api"), []byte(strings.Join([]string{"the report dates are off", "Looking at the open issues first.", "⚙ spawn fix the report dates", ""}, "\n")), 0o644)
	got := repoVesselLive()
	if len(got) != 1 || !got[0].Vessel || got[0].Name != "shop-api" {
		t.Fatalf("live: %+v", got)
	}
	if !strings.Contains(got[0].What, "the report dates are off") {
		t.Errorf("what %q, step %q", got[0].What, got[0].Step)
	}
}
