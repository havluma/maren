// Package keyring is maren's one keyring: every credential maren uses (a
// model's API key, an environment's password or token) is kept here, in
// the operating system's secret store when there is one (Windows
// Credential Manager, the macOS Keychain, Linux secret-service), else in an
// encrypted file only this user can read.
//
// Values never go into maren's config, memory, the harbor's folder,
// transcripts or logs: only names do (List). A value leaves the keyring
// only into the process that needs it (Get).
package keyring

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/havluma/maren/internal/config"
	"github.com/havluma/maren/internal/filelock"
)

// ErrNotFound: no key of that name.
var ErrNotFound = errors.New("no such key in the keyring")

// Key is a key's name and where it is kept (never its value).
type Key struct {
	Name  string
	Where string
}

// store is one place keys are kept.
type store interface {
	name() string
	get(ctx context.Context, n string) (string, bool, error)
	set(ctx context.Context, n, v string) error
	del(ctx context.Context, n string) error
}

// Dir is the keyring's folder in maren's home (the encrypted file, its
// key, and the names of the keys in the system's store).
func Dir() string { return filepath.Join(config.Home(), "keyring") }

// ModeEnv chooses the store: "file" keeps keys in the encrypted file even
// where the system has a store (a headless server, tests).
const ModeEnv = "MAREN_KEYRING"

// system is the operating system's store (nil: none here). Tests replace it.
var system = systemStore

func osStore() store {
	if m := strings.ToLower(firstEnv(ModeEnv)); m == "file" {
		return nil
	}
	return system()
}

func firstEnv(names ...string) string {
	for _, n := range names {
		if v := os.Getenv(n); v != "" {
			return v
		}
	}
	return ""
}

var validName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// ValidName says why a key name cannot be used (nil: it can).
func ValidName(n string) error {
	if !validName.MatchString(n) {
		return fmt.Errorf("%q is not a key name: letters, digits, . _ - (at most 64), e.g. anthropic or example-dev-sql", n)
	}
	return nil
}

var mu sync.Mutex

// lock holds the keyring for one change, also against other processes.
func lock() (func(), error) {
	mu.Lock()
	if err := os.MkdirAll(Dir(), 0o700); err != nil {
		mu.Unlock()
		return nil, err
	}
	unlock, err := filelock.Lock(filepath.Join(Dir(), "lock"), "the keyring is busy (another maren changes it)")
	if err != nil {
		mu.Unlock()
		return nil, err
	}
	return func() { unlock(); mu.Unlock() }, nil
}

// Get returns a key's value: from the system's store, else the file.
func Get(name string) (string, error) {
	if err := ValidName(name); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), storeTimeout)
	defer cancel()
	if s := osStore(); s != nil {
		if v, ok, err := s.get(ctx, name); err == nil && ok {
			return v, nil
		}
	}
	m, err := fileStore{}.load()
	if err != nil {
		return "", err
	}
	if v, ok := m[name]; ok {
		return v, nil
	}
	return "", fmt.Errorf("%s: %w (maren seal set %s)", name, ErrNotFound, name)
}

// Set keeps a key (replacing one of the same name) and says where.
func Set(name, value string) (string, error) {
	if err := ValidName(name); err != nil {
		return "", err
	}
	if value == "" {
		return "", errors.New("an empty key is no key")
	}
	unlock, err := lock()
	if err != nil {
		return "", err
	}
	defer unlock()
	ctx, cancel := context.WithTimeout(context.Background(), storeTimeout)
	defer cancel()
	where := ""
	if s := osStore(); s != nil {
		if err := s.set(ctx, name, value); err == nil {
			where = s.name()
			if err := addName(name); err != nil {
				return "", err
			}
			_ = fileStore{}.del(name) // one place per key
		} else {
			where = fmt.Sprintf("%s (the system's store refused it: %v)", fileStore{}.name(), err)
		}
	}
	if where == "" || strings.HasPrefix(where, fileStore{}.name()) {
		if err := (fileStore{}).set(name, value); err != nil {
			return "", err
		}
		if where == "" {
			where = fileStore{}.name()
		}
	}
	return where, nil
}

// Delete removes a key everywhere it is kept; false when there was none.
func Delete(name string) (bool, error) {
	if err := ValidName(name); err != nil {
		return false, err
	}
	unlock, err := lock()
	if err != nil {
		return false, err
	}
	defer unlock()
	ctx, cancel := context.WithTimeout(context.Background(), storeTimeout)
	defer cancel()
	found := false
	if s := osStore(); s != nil {
		if _, ok, _ := s.get(ctx, name); ok {
			found = true
			if err := s.del(ctx, name); err != nil {
				return found, err
			}
		}
	}
	names := loadNames()
	if names[name] {
		delete(names, name)
		if err := saveNames(names); err != nil {
			return found, err
		}
	}
	m, err := fileStore{}.load()
	if err != nil {
		return found, err
	}
	if _, ok := m[name]; ok {
		found = true
		if err := (fileStore{}).del(name); err != nil {
			return found, err
		}
	}
	return found, nil
}

// List names the keys and where each is kept, never a value.
func List() ([]Key, error) {
	seen := map[string]string{}
	if s := osStore(); s != nil {
		for n := range loadNames() {
			seen[n] = s.name()
		}
	}
	m, err := fileStore{}.load()
	if err != nil {
		return nil, err
	}
	for n := range m {
		if _, ok := seen[n]; !ok {
			seen[n] = fileStore{}.name()
		}
	}
	out := make([]Key, 0, len(seen))
	for n, w := range seen {
		out = append(out, Key{n, w})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Names are the names of the keys.
func Names() []string {
	ks, _ := List()
	out := make([]string, len(ks))
	for i, k := range ks {
		out[i] = k.Name
	}
	return out
}

// Where is where a new key would be kept.
func Where() string {
	if s := osStore(); s != nil {
		return s.name()
	}
	return fileStore{}.name()
}
