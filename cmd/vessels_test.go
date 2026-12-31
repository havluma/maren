package cmd

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/havluma/maren/internal/config"
	"github.com/havluma/maren/internal/keys"
)

func TestKnownVessels(t *testing.T) {
	home := t.TempDir()
	t.Setenv("MAREN_HOME", home)
	t.Setenv("OWEN_HOME", home)

	vs := knownVessels()
	if len(vs) != 1 || vs[0].Name != "harbor" || vs[0].Voice != filepath.Join(harborDir(), "voice.log") {
		t.Fatalf("only the harbor is known at first: %+v", vs)
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "vessel.toml"), []byte("name = \"wick\"\n[content]\nvoice = \"said/voice.log\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := config.SetInTable("vessels", "wick", filepath.ToSlash(dir)); err != nil {
		t.Fatal(err)
	}
	vs = knownVessels()
	if len(vs) != 2 || vs[1].Name != "wick" || vs[1].Voice != filepath.Join(dir, "said", "voice.log") {
		t.Fatalf("wick is heard through [content] voice: %+v", vs)
	}
}

// The console's look keeps each vessel's manifest while its files stay as they were: a
// vessel met later, or a voice changed in its vessel.toml, is heard at the next look.
func TestKnownVesselsSeeAChangedManifest(t *testing.T) {
	home := t.TempDir()
	t.Setenv("MAREN_HOME", home)
	dir := filepath.Join(home, "vessels", "ears")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if vs := repoVesselVoices(); len(vs) != 0 {
		t.Fatalf("a folder without a manifest is no vessel: %+v", vs)
	}
	if err := os.WriteFile(filepath.Join(dir, "PURPOSE.md"), []byte("# listens\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if vs := repoVesselVoices(); len(vs) != 1 || vs[0].Name != "ears" || vs[0].Voice != filepath.Join(dir, "voice.log") {
		t.Fatalf("a PURPOSE.md made it a vessel: %+v", vs)
	}
	if err := os.WriteFile(filepath.Join(dir, "vessel.toml"), []byte("[vessel]\nname = \"ears\"\npurpose = \"listens\"\n[content]\nvoice = \"said/voice.log\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if vs := repoVesselVoices(); len(vs) != 1 || vs[0].Voice != filepath.Join(dir, "said", "voice.log") {
		t.Fatalf("the voice of its new vessel.toml: %+v", vs)
	}
	if vesselDir("ears") != dir {
		t.Fatalf("vesselDir(ears) = %q", vesselDir("ears"))
	}
}

// A live vessel's [[mcp]] header env names get their values from the keyring
// (MCPKEY_TEST_HDR: key mcpkey-test-hdr, listed for it in [mcp_keys]), unless the env has
// them already; a vessel without [[mcp]] gets nothing extra.
func TestLiveEnvMCPHeaderKeys(t *testing.T) {
	t.Setenv("MAREN_HOME", t.TempDir())
	old := keys.Default
	keys.Default = tokenStore{"mcpkey-test-hdr": "v1"}
	defer func() { keys.Default = old }()
	if err := os.WriteFile(config.GlobalPath(), []byte("[mcp_keys]\nkeyed = [\"mcpkey-test-hdr\"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(vesselsDir(), "keyed")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	toml := "[vessel]\nname = \"keyed\"\npurpose = \"tests\"\n\n[[mcp]]\nname = \"guide\"\nurl = \"http://127.0.0.1:1/mcp\"\nheaders = { \"X-K\" = \"MCPKEY_TEST_HDR\" }\n"
	if err := os.WriteFile(filepath.Join(dir, "vessel.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	plain := t.TempDir()
	if err := os.WriteFile(filepath.Join(plain, "vessel.toml"), []byte("[vessel]\nname = \"plain\"\npurpose = \"tests\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MCPKEY_TEST_HDR", "")
	os.Unsetenv("MCPKEY_TEST_HDR")
	has := func(env []string) []string {
		return slices.DeleteFunc(slices.Clone(env), func(kv string) bool { return !strings.HasPrefix(kv, "MCPKEY_TEST_HDR=") })
	}
	if got := has(liveEnv(dir)); !slices.Equal(got, []string{"MCPKEY_TEST_HDR=v1"}) {
		t.Fatalf("the keyring's value: %q", got)
	}
	if got := has(liveEnv(plain)); len(got) != 0 {
		t.Fatalf("a vessel without [[mcp]] gets nothing: %q", got)
	}
	if len(liveEnv(plain)) != len(liveEnv("")) {
		t.Fatalf("a vessel without [[mcp]] gets no extra entry")
	}
	t.Setenv("MCPKEY_TEST_HDR", "fromenv")
	if got := has(liveEnv(dir)); !slices.Equal(got, []string{"MCPKEY_TEST_HDR=fromenv"}) {
		t.Fatalf("the env's own value stays: %q", got)
	}
}

// A vessel writes its own vessel.toml, so it may name any key there: a keyring key is read
// for it only when config.toml's [mcp_keys] lists that key for that vessel (by where it
// lives, not by the name it gives itself). The harbor gets guide-harbor, never
// havluma-github; another vessel, or a folder elsewhere called harbor, gets nothing.
func TestLiveEnvMCPKeysGated(t *testing.T) {
	home := t.TempDir()
	t.Setenv("MAREN_HOME", home)
	old := keys.Default
	keys.Default = tokenStore{"guide-harbor": "guide-secret", "havluma-github": "gh-secret"}
	defer func() { keys.Default = old }()
	if err := os.WriteFile(config.GlobalPath(), []byte("person = \"Ada\"\n\n[mcp_keys]\nharbor = [\"guide-harbor\"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mcp := "\n[[mcp]]\nname = \"guide\"\nurl = \"http://127.0.0.1:1/mcp\"\nheaders = { \"X-G\" = \"GUIDE_HARBOR\", \"X-H\" = \"HAVLUMA_GITHUB\" }\n"
	put := func(dir, name string) string {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "vessel.toml"), []byte("[vessel]\nname = \""+name+"\"\npurpose = \"tests\"\n"+mcp), 0o644); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	harbor := put(harborDir(), "harbor")
	other := put(filepath.Join(vesselsDir(), "other"), "other")
	elsewhere := put(filepath.Join(t.TempDir(), "harbor"), "harbor")
	for _, n := range []string{"GUIDE_HARBOR", "HAVLUMA_GITHUB"} {
		t.Setenv(n, "")
		os.Unsetenv(n)
	}
	has := func(env []string) []string {
		return slices.DeleteFunc(slices.Clone(env), func(kv string) bool {
			return !strings.HasPrefix(kv, "GUIDE_HARBOR=") && !strings.HasPrefix(kv, "HAVLUMA_GITHUB=")
		})
	}
	if got := has(liveEnv(harbor)); !slices.Equal(got, []string{"GUIDE_HARBOR=guide-secret"}) {
		t.Fatalf("the harbor gets only the key listed for it: %q", got)
	}
	if got := has(liveEnv(other)); len(got) != 0 {
		t.Fatalf("a vessel nothing is listed for gets nothing: %q", got)
	}
	if got := has(liveEnv(elsewhere)); len(got) != 0 {
		t.Fatalf("a folder elsewhere called harbor gets nothing: %q", got)
	}
}
