package providers

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/havluma/maren/internal/keys"
	"github.com/havluma/oar"
)

type fakeKeys map[string]string

func (f fakeKeys) Get(n string) (string, error) {
	if v, ok := f[n]; ok {
		return v, nil
	}
	return "", keys.ErrNotFound
}
func (fakeKeys) Where() string { return "the test keyring" }

func setup(t *testing.T, ks fakeKeys) {
	t.Helper()
	t.Setenv("MAREN_HOME", t.TempDir())
	t.Setenv("OAR_AUTH_FILE", filepath.Join(t.TempDir(), "auth.json")) // never this machine's Claude login
	old := keys.Default
	keys.Default = ks
	t.Cleanup(func() { keys.Default = old })
}

func TestAnthropicAuth(t *testing.T) {
	ks := fakeKeys{}
	setup(t, ks)
	t.Setenv("ANTHROPIC_API_KEY", "from-env")
	auth := AnthropicAuth()
	if got := oar.Which(auth); got != "ANTHROPIC_API_KEY" {
		t.Errorf("env: %q", got)
	}
	ks["anthropic"] = "from-ring"
	r, _ := http.NewRequest("GET", "http://x/", nil)
	if err := auth.Apply(r); err != nil || r.Header.Get("x-api-key") != "from-ring" || oar.Which(auth) != "keyring anthropic" {
		t.Errorf("keyring: %v %q", err, r.Header.Get("x-api-key"))
	}
	delete(ks, "anthropic")
	t.Setenv("ANTHROPIC_API_KEY", "")
	if err := oar.Has(auth); !errors.Is(err, oar.ErrNoCredentials) {
		t.Errorf("none: %v", err)
	}
}

// The credential the oar really uses is named plainly (#166): its own
// Claude login first, an API key only when one is used, never the secret.
func TestAnthropicCredential(t *testing.T) {
	setup(t, fakeKeys{})
	t.Setenv("ANTHROPIC_API_KEY", "")
	if got := AnthropicCredential(); got != "" {
		t.Errorf("none: %q", got)
	}
	t.Setenv("ANTHROPIC_API_KEY", "sk-ant-env-secret")
	if got := AnthropicCredential(); got != "your API key (ANTHROPIC_API_KEY)" {
		t.Errorf("the variable's key: %q", got)
	}
	keys.Default = fakeKeys{AnthropicKeyring: "sk-ant-ring-secret"}
	if got := AnthropicCredential(); got != "your API key (keyring anthropic)" {
		t.Errorf("the keyring's key: %q", got)
	}
	auth := os.Getenv("OAR_AUTH_FILE")
	if err := os.WriteFile(auth, []byte(`{"anthropic":{"type":"oauth","access":"at-secret","refresh":"rt-secret","expires":4102444800000}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := AnthropicCredential(); got != "your Claude login (oar)" {
		t.Errorf("the oar's login (before any key): %q", got)
	}
}

// maren keeps the oar's login where it was (#190): OAR_HOME, the oar
// command's own folder, does not move it, and the login names maren's
// command to sign in again (the oar says it when the login is gone).
func TestLoginStays(t *testing.T) {
	setup(t, fakeKeys{})
	file := os.Getenv("OAR_AUTH_FILE")
	t.Setenv("OAR_HOME", t.TempDir())
	if got := AuthFile(); got != file {
		t.Errorf("auth file %q, want %q", got, file)
	}
	t.Setenv("OAR_AUTH_FILE", "")
	if got, want := AuthFile(), oar.AuthFile(func(k string) string {
		if k == "OAR_HOME" {
			return ""
		}
		return os.Getenv(k)
	}); got != want || strings.HasPrefix(got, os.Getenv("OAR_HOME")) {
		t.Errorf("without OAR_AUTH_FILE: %q, want %q", got, want)
	}
	t.Setenv("OAR_AUTH_FILE", file)
	if l := Login(); l.Path != file || l.Relogin != Relogin || !strings.Contains(Relogin, "maren oar login") {
		t.Errorf("login %q, relogin %q", l.Path, l.Relogin)
	}
}
