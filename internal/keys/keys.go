// Package keys reads the keys maren's model providers need, by name. Only
// names are ever shown or written down; a key's value goes straight to the
// provider it belongs to.
//
// Two places hold keys: the keyring (Default: maren's keyring, internal/
// keyring, in the system's secret store) and the environment (a variable of
// the key's name). The oar reads them through its Credentials seam (see
// providers.AnthropicAuth), so a key never passes through a prompt.
package keys

import (
	"errors"
	"os"
	"strings"

	"github.com/havluma/maren/internal/keyring"
)

// Store reads keys by name.
type Store interface {
	// Get returns the key of name, or ErrNotFound.
	Get(name string) (string, error)
	// Where says where the store keeps its keys, for people.
	Where() string
}

// ErrNotFound: the store has no key of that name.
var ErrNotFound = errors.New("no such key")

// None holds no keys (tests).
type None struct{}

// Get finds nothing.
func (None) Get(string) (string, error) { return "", ErrNotFound }

// Where is "no keyring".
func (None) Where() string { return "no keyring" }

// Keyring is maren's keyring (maren seal set/list/rm) as a Store.
type Keyring struct{}

// Get reads a key from the keyring; a key it does not hold is ErrNotFound,
// and so is a name the keyring cannot hold (an environment variable's).
func (Keyring) Get(name string) (string, error) {
	if keyring.ValidName(name) != nil {
		return "", ErrNotFound
	}
	v, err := keyring.Get(name)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", ErrNotFound
	}
	return v, err
}

// Where is "the keyring (<where it keeps keys>)".
func (Keyring) Where() string { return "the keyring (" + keyring.Where() + ")" }

// Default is the keyring (tests replace it).
var Default Store = Keyring{}

// FromKeyring reads a key from the keyring only.
func FromKeyring(name string) (string, error) {
	if strings.TrimSpace(name) == "" {
		return "", ErrNotFound
	}
	return Default.Get(name)
}

// FromEnv reads a key from the environment variable of its name.
func FromEnv(name string) (string, error) {
	if v := strings.TrimSpace(os.Getenv(name)); v != "" && strings.TrimSpace(name) != "" {
		return v, nil
	}
	return "", ErrNotFound
}

// Get reads a key from the keyring, else the environment.
func Get(name string) (string, error) {
	if k, err := FromKeyring(name); err == nil {
		return k, nil
	}
	return FromEnv(name)
}

// Has reports whether a key of that name is there.
func Has(name string) bool {
	_, err := Get(name)
	return err == nil
}

// Where says where keys are looked for, for people.
func Where() string { return Default.Where() + " or the environment" }
