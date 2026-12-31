package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A remote vessel goes into [remote_vessels]: the table is made when missing, a key
// replaced in place, removed again, and everything else is kept.
func TestSetInTable(t *testing.T) {
	h := withHome(t)
	p := filepath.Join(h, "config.toml")
	orig := "# mine\ntheme = \"light\"\n\n[vessels]\nwhale = \"pi\" # keep\n\n[agents.pi]\ncommand = \"pi\"\n"
	if err := os.WriteFile(p, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SetInTable("remote_vessels", "whale", "vant:qwen3:8b"); err != nil {
		t.Fatal(err)
	}
	if err := SetInTable("remote_vessels", "talk", "ollama:llama3.2"); err != nil {
		t.Fatal(err)
	}
	if err := SetInTable("remote_vessels", "whale", "anthropic:haiku"); err != nil {
		t.Fatal(err)
	}
	g, err := LoadGlobal()
	if err != nil {
		t.Fatal(err)
	}
	if g.RemoteVessels["whale"] != "anthropic:haiku" || g.RemoteVessels["talk"] != "ollama:llama3.2" || g.Theme != "light" || g.Vessels["whale"] != "pi" {
		t.Errorf("%+v %q %v", g.RemoteVessels, g.Theme, g.Vessels)
	}
	b, _ := os.ReadFile(p)
	if !strings.HasPrefix(string(b), orig) || strings.Count(string(b), "[remote_vessels]") != 1 {
		t.Errorf("file:\n%s", b)
	}
	// into an existing table, before the next one
	if err := SetInTable("vessels", "girl", "oar"); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(p)
	if !strings.Contains(string(b), "whale = \"pi\" # keep\ngirl = \"oar\"\n\n[agents.pi]") {
		t.Errorf("file:\n%s", b)
	}
	if err := SetInTable("remote_vessels", "whale", ""); err != nil {
		t.Fatal(err)
	}
	if g, _ := LoadGlobal(); g.RemoteVessels["whale"] != "" || g.RemoteVessels["talk"] == "" {
		t.Errorf("%+v", g.RemoteVessels)
	}
	if SetInTable("remote_vessels", "a b", "x") == nil || SetInTable("ro\"les", "a", "x") == nil {
		t.Error("odd names taken")
	}
}
