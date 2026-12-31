package hosts

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestParseProbe(t *testing.T) {
	out := "version=maren version v0.5.0-3-gabc1234\ndisk=1048576\nload=0,42\ncpus=4\npi=1.5.0\nswept=2\nprobe=ok\n"
	h, ok := ParseProbe(out)
	if !ok || h.Version != "v0.5.0-3-gabc1234" || h.DiskFree != 1<<30 || h.Load != 0.42 || h.CPUs != 4 || h.Swept != 2 || h.Pi != "1.5.0" || !h.PiLooked {
		t.Fatalf("parse: %+v %v", h, ok)
	}
	if h.KeysLooked {
		t.Error("an older maren says nothing of keys")
	}
	h, _ = ParseProbe("keys=anthropic example-dev-sql\nprobe=ok\n")
	if !h.KeysLooked || strings.Join(h.Keys, ",") != "anthropic,example-dev-sql" {
		t.Errorf("keys: %+v", h)
	}
	if h, _ = ParseProbe("keys=\nanthropic_env=1\nprobe=ok\n"); !h.KeysLooked || len(h.Keys) != 0 || !h.AnthropicEnv {
		t.Errorf("an empty keyring: %+v", h)
	}
	if h, _ = ParseProbe("keys=\noar_login=1\nprobe=ok\n"); !h.OarLogin || h.AnthropicEnv {
		t.Errorf("the oar's login: %+v", h)
	}
	if _, ok := ParseProbe("bash: maren: command not found\n"); ok {
		t.Error("a broken look is not a probe")
	}
}

func TestHowAFriendIs(t *testing.T) {
	now := time.Now()
	well := Health{Reachable: true, DiskFree: 40 << 30, Load: 1, CPUs: 4}
	if well.Burdened() != "" {
		t.Errorf("well friend: %q", well.Burdened())
	}
	low := Health{Reachable: true, DiskFree: 1 << 30, CPUs: 4}
	if !strings.Contains(low.Burdened(), "low on disk") {
		t.Errorf("low: %q", low.Burdened())
	}
	busy := Health{Reachable: true, DiskFree: 40 << 30, Load: 9, CPUs: 4}
	if !strings.Contains(busy.Burdened(), "busy") {
		t.Errorf("busy: %q", busy.Burdened())
	}
	away := Health{LastSeen: now.Add(-3 * 24 * time.Hour)}
	if !away.Silent(now) || away.Burdened() == "" {
		t.Error("a friend away for days is silent and gets no work")
	}
	if (Health{LastSeen: now.Add(-time.Hour)}).Silent(now) {
		t.Error("an hour away is not silent yet")
	}
	if (Health{Reachable: true}).LowOnDisk() {
		t.Error("unknown disk is not low")
	}
}

func TestCareIsKept(t *testing.T) {
	t.Setenv("MAREN_HOME", t.TempDir())
	f := &Friend{Health: Health{Reachable: true, Version: "v1.0.0"}}
	for i := 0; i < 20; i++ {
		f.Note(time.Now(), "deed")
	}
	if len(f.Deeds) != keepDeeds {
		t.Errorf("deeds kept: %d", len(f.Deeds))
	}
	if err := SaveCare(map[string]*Friend{"vant": f}); err != nil {
		t.Fatal(err)
	}
	c := LoadCare()
	if c["vant"] == nil || c["vant"].Version != "v1.0.0" || len(RecentDeeds(c, time.Now().Add(-time.Hour))) != keepDeeds {
		t.Errorf("loaded: %+v", c["vant"])
	}
}

// The look runs in sh on Linux and macOS: it reads the version, disk and
// load, and sweeps an old maren.new left by an interrupted update.
func TestProbeScriptRuns(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil || runtime.GOOS == "windows" {
		t.Skip("needs a POSIX sh")
	}
	home := t.TempDir()
	bin := filepath.Join(home, ".local", "bin")
	_ = os.MkdirAll(bin, 0o755)
	_ = os.WriteFile(filepath.Join(bin, "maren"), []byte("#!/bin/sh\necho maren version v9.9.9\n"), 0o755)
	stale := filepath.Join(bin, "maren.new")
	_ = os.WriteFile(stale, []byte("half"), 0o755)
	old := time.Now().Add(-time.Hour)
	_ = os.Chtimes(stale, old, old)
	c := exec.Command("sh", "-c", (&Host{}).ProbeScript())
	c.Env = append(os.Environ(), "HOME="+home)
	out, err := c.Output()
	if err != nil {
		t.Fatalf("%v %s", err, out)
	}
	h, ok := ParseProbe(string(out))
	if !ok || h.Version != "v9.9.9" || h.DiskFree <= 0 || h.CPUs <= 0 || h.Swept != 1 {
		t.Errorf("look: %+v\n%s", h, out)
	}
	if _, err := os.Stat(stale); err == nil {
		t.Error("the stale maren.new is still there")
	}
}
