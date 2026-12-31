package cmd

import (
	"os"
	"path/filepath"
	"runtime/debug"
	"testing"
)

// An oar of another version than maren's is replaced by the tide (19 Nov:
// an oar from the day before did not know --turn), and the harbor's turns
// only run as a process with the oar that fits.
func TestOarOfAnotherVersionIsReplaced(t *testing.T) {
	info := &debug.BuildInfo{Main: debug.Module{Path: "github.com/havluma/maren"}, Deps: []*debug.Module{{Path: oarModule, Version: "v1"}}}
	if v := oarDepVersion(info); v != "v1" {
		t.Errorf("maren's oar: %q", v)
	}
	info.Deps[0].Replace = &debug.Module{Path: "../oar", Version: "v2"}
	if v := oarDepVersion(info); v != "v2" {
		t.Errorf("a replaced oar: %q", v)
	}
	if v := oarDepVersion(&debug.BuildInfo{Main: debug.Module{Path: oarModule, Version: "v3"}}); v != "v3" {
		t.Errorf("the oar itself: %q", v)
	}
	// the oar under another owner (a module move) is still found, and the
	// path to build it from is the one the new maren uses
	moved := &debug.BuildInfo{Main: debug.Module{Path: "github.com/someone/maren"}, Deps: []*debug.Module{{Path: "github.com/someone/carrier", Version: "c1"}, {Path: "github.com/someone/oar", Version: "v4"}}}
	if m, v := oarDep(moved); m != "github.com/someone/oar" || v != "v4" {
		t.Errorf("a moved oar: %q %q", m, v)
	}

	bin := t.TempDir()
	cur := filepath.Join(bin, exeName("maren"))
	to := filepath.Join(bin, exeName("oar"))
	_ = os.WriteFile(to, []byte("old oar"), 0o755)
	if oarFits(to) {
		t.Error("an oar of unknown version fits")
	}
	_ = os.MkdirAll(tideDir(), 0o755)
	_ = os.WriteFile(tideOarNext(), []byte("new oar"), 0o755)
	_ = os.WriteFile(tideVesselNext(), []byte("new vessel"), 0o755)
	if err := installOar(cur); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(to); string(b) != "new oar" {
		t.Errorf("installed: %q", b)
	}
	if b, _ := os.ReadFile(to + ".old"); string(b) != "old oar" {
		t.Errorf("moved aside: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(bin, exeName("vessel"))); string(b) != "new vessel" {
		t.Errorf("the vessel command installed: %q", b)
	}
	if exists(tideOarNext()) || exists(tideVesselNext()) {
		t.Error("the prepared oar stayed")
	}
}

// A new maren whose oar is neither prepared nor beside maren does not get
// swapped in; with the oar prepared it may.
func TestOarMismatchBlocksSwap(t *testing.T) {
	// a maren whose oar version cannot be read is not swapped in (21 Nov:
	// after a module move the old maren read "" and kept the old oar)
	bin := t.TempDir()
	cur := filepath.Join(bin, exeName("maren"))
	next := filepath.Join(bin, "next")
	_ = os.WriteFile(next, []byte("not a go program"), 0o755)
	if why := oarBlocksSwap(cur, next); why == "" {
		t.Error("a maren with an unreadable oar version is swapped in")
	}
	// this test binary is built with an oar: no oar beside it blocks
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if oarVersionOf(self) == "" {
		t.Skip("the test binary has no oar version")
	}
	if why := oarBlocksSwap(cur, self); why == "" {
		t.Error("no oar beside maren, none prepared: the swap is not blocked")
	}
	_ = os.WriteFile(filepath.Join(bin, exeName("oar")), []byte("old oar"), 0o755)
	if why := oarBlocksSwap(cur, self); why == "" {
		t.Error("an oar of another version beside maren does not block")
	}
}
