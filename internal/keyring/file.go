package keyring

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// storeTimeout bounds a call to the system's store (a locked keyring may
// wait for a prompt that never comes on a server).
const storeTimeout = 15 * time.Second

// fileStore keeps keys in keys.enc, encrypted (AES-256-GCM) with a random
// key in the file beside it; both are readable by this user only. It
// keeps values out of plain sight (a grep, a backup of one file, an
// agent's read tool, which refuses the folder), not from this user.
type fileStore struct{}

func (fileStore) name() string { return "encrypted file" }

func dataPath() string { return filepath.Join(Dir(), "keys.enc") }
func keyPath() string  { return filepath.Join(Dir(), "file.key") }

func fileKey(create bool) ([]byte, error) {
	b, err := os.ReadFile(keyPath())
	if err == nil && len(b) == 32 {
		return b, nil
	}
	if err == nil {
		return nil, fmt.Errorf("%s is not a key (32 bytes); the keyring file cannot be read", keyPath())
	}
	if !os.IsNotExist(err) || !create {
		return nil, err
	}
	b = make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(Dir(), 0o700); err != nil {
		return nil, err
	}
	return b, writeFile(keyPath(), b)
}

func (fileStore) load() (map[string]string, error) {
	m := map[string]string{}
	data, err := os.ReadFile(dataPath())
	if os.IsNotExist(err) {
		return m, nil
	}
	if err != nil {
		return nil, err
	}
	key, err := fileKey(false)
	if err != nil {
		return nil, fmt.Errorf("the keyring file has no key: %w", err)
	}
	g, err := gcm(key)
	if err != nil {
		return nil, err
	}
	if len(data) < g.NonceSize() {
		return nil, errors.New("the keyring file is damaged")
	}
	plain, err := g.Open(nil, data[:g.NonceSize()], data[g.NonceSize():], []byte("maren keyring"))
	if err != nil {
		return nil, errors.New("the keyring file is damaged or its key changed")
	}
	if err := json.Unmarshal(plain, &m); err != nil {
		return nil, errors.New("the keyring file is damaged")
	}
	return m, nil
}

func (f fileStore) save(m map[string]string) error {
	key, err := fileKey(true)
	if err != nil {
		return err
	}
	g, err := gcm(key)
	if err != nil {
		return err
	}
	plain, err := json.Marshal(m)
	if err != nil {
		return err
	}
	nonce := make([]byte, g.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	return writeFile(dataPath(), g.Seal(nonce, nonce, plain, []byte("maren keyring")))
}

func (f fileStore) set(n, v string) error {
	m, err := f.load()
	if err != nil {
		return err
	}
	m[n] = v
	return f.save(m)
}

func (f fileStore) del(n string) error {
	m, err := f.load()
	if err != nil {
		return err
	}
	if _, ok := m[n]; !ok {
		return nil
	}
	delete(m, n)
	return f.save(m)
}

func gcm(key []byte) (cipher.AEAD, error) {
	b, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(b)
}

// writeFile writes a file only this user may read, whole or not at all.
func writeFile(p string, b []byte) error {
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// The names of the keys in the system's store (it cannot list them
// itself everywhere); names are no secrets.
func namesPath() string { return filepath.Join(Dir(), "names.json") }

func loadNames() map[string]bool {
	m := map[string]bool{}
	if b, err := os.ReadFile(namesPath()); err == nil {
		var l []string
		if json.Unmarshal(b, &l) == nil {
			for _, n := range l {
				m[n] = true
			}
		}
	}
	return m
}

func saveNames(m map[string]bool) error {
	l := make([]string, 0, len(m))
	for n := range m {
		l = append(l, n)
	}
	b, _ := json.Marshal(sortedStrings(l))
	return writeFile(namesPath(), b)
}

func addName(n string) error {
	m := loadNames()
	if m[n] {
		return nil
	}
	m[n] = true
	return saveNames(m)
}

func sortedStrings(l []string) []string {
	for i := 1; i < len(l); i++ {
		for j := i; j > 0 && l[j] < l[j-1]; j-- {
			l[j], l[j-1] = l[j-1], l[j]
		}
	}
	return l
}
