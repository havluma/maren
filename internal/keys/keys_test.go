package keys_test

import (
	"net/http"
	"path/filepath"
	"testing"

	"github.com/havluma/maren/internal/keyring"
	"github.com/havluma/maren/internal/keys"
	"github.com/havluma/maren/internal/providers"
	"github.com/havluma/oar"
)

// maren's keyring is the first Credentials source of the anthropic
// provider: its "anthropic" key authorizes the oar's requests, before
// ANTHROPIC_API_KEY; nothing else is read.
func TestKeyringIsTheOarsCredentials(t *testing.T) {
	t.Setenv("MAREN_HOME", t.TempDir())
	t.Setenv(keyring.ModeEnv, "file")
	t.Setenv(providers.AnthropicEnv, "")
	t.Setenv("OAR_AUTH_FILE", filepath.Join(t.TempDir(), "auth.json")) // never this machine's Claude login
	old := keys.Default
	keys.Default = keys.Keyring{}
	t.Cleanup(func() { keys.Default = old })

	auth := providers.AnthropicAuth()
	if err := oar.Has(auth); err == nil {
		t.Fatal("credentials without any key")
	}
	t.Setenv(providers.AnthropicEnv, "sk-from-env")
	if got := oar.Which(auth); got != providers.AnthropicEnv {
		t.Errorf("only the variable: %q", got)
	}
	if _, err := keyring.Set("anthropic", "sk-from-the-keyring"); err != nil {
		t.Fatal(err)
	}
	r, _ := http.NewRequest("POST", "http://x/", nil)
	if err := auth.Apply(r); err != nil || r.Header.Get("x-api-key") != "sk-from-the-keyring" {
		t.Errorf("the keyring first: %v %q", err, r.Header.Get("x-api-key"))
	}
	if got := oar.Which(auth); got != "keyring anthropic" {
		t.Errorf("which: %q", got)
	}
	// a provider whose key is named like a variable is read from the
	// keyring too, else the environment
	if _, err := keyring.Set("OPENROUTER_API_KEY", "or-key"); err != nil {
		t.Fatal(err)
	}
	if v, err := keys.Get("OPENROUTER_API_KEY"); err != nil || v != "or-key" {
		t.Errorf("by name: %q %v", v, err)
	}
	if _, err := keys.FromKeyring("not a key name"); err != keys.ErrNotFound {
		t.Errorf("a name the keyring cannot hold: %v", err)
	}
}
