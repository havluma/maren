// Package providers holds the oar's credentials for Anthropic as maren
// keeps them: its own Claude login (maren oar login), the keyring's key,
// ANTHROPIC_API_KEY. Which model a vessel runs on, and on which provider,
// is its vessel.toml's ([needs] model, [provider]; WINDOW 11), not maren's.
package providers

import (
	"os"

	"github.com/havluma/maren/internal/keys"
	"github.com/havluma/oar"
)

// AnthropicKeyring is the name of Anthropic's API key in the keyring;
// AnthropicEnv the environment variable tried after it.
const (
	AnthropicKeyring = "anthropic"
	AnthropicEnv     = "ANTHROPIC_API_KEY"
)

// AnthropicAuth are the oar's credentials for Anthropic: its own Claude
// subscription login when there is one (maren oar login), then the key
// "anthropic" in the keyring, then ANTHROPIC_API_KEY. Never another
// tool's login.
func AnthropicAuth() oar.Credentials {
	login, keyring, variable := anthropicSources()
	return oar.First(login, keyring, variable)
}

// anthropicSources are the credentials in the order they are tried: the
// oar's own login, the keyring's key, the variable's.
func anthropicSources() (login, keyring, variable oar.Credentials) {
	return Login(),
		oar.Key{From: "keyring " + AnthropicKeyring, Header: "x-api-key", Get: func() (string, error) { return keys.FromKeyring(AnthropicKeyring) }},
		oar.Key{From: AnthropicEnv, Header: "x-api-key", Get: func() (string, error) { return keys.FromEnv(AnthropicEnv) }}
}

// Relogin is the command that signs the oar in again, named in its errors
// when its login is gone or cannot be refreshed.
const Relogin = "maren oar login"

// AuthFile is where maren keeps the oar's Claude login, as before the oar
// stood on its own (#190): OAR_AUTH_FILE, else the oar's file in the user's
// config folder. OAR_HOME (the oar command's own folder) does not move it,
// so the login made with maren oar login is always the one maren uses.
func AuthFile() string {
	return oar.AuthFile(func(k string) string {
		if k == "OAR_HOME" {
			return ""
		}
		return os.Getenv(k)
	})
}

// Login is the oar's Claude subscription login in AuthFile; when it is
// gone, its errors say to sign in with maren oar login.
func Login() *oar.Subscription {
	s := oar.NewSubscription(AuthFile())
	s.Relogin = Relogin
	return s
}

// LoginLabel names the oar's own Claude login, as people read it.
const LoginLabel = "your Claude login (oar)"

// AnthropicCredential names, for people, the credential the oar really
// uses now (#166): LoginLabel for its own Claude login, "your API key
// (<where>)" only when a key is used; "" when it has none. Never the secret.
func AnthropicCredential() string {
	_, keyring, variable := anthropicSources()
	switch {
	case !oar.LoginExpires(AuthFile()).IsZero():
		// the login is in its file (read only: naming it never refreshes
		// it over the network)
		return LoginLabel
	case oar.Has(keyring) == nil:
		return "your API key (" + keyring.Name() + ")"
	case oar.Has(variable) == nil:
		return "your API key (" + variable.Name() + ")"
	}
	return ""
}
