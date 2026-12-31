package keyring

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/havluma/maren/internal/config"
)

func home(t *testing.T) {
	t.Helper()
	t.Setenv("MAREN_HOME", t.TempDir())
	t.Setenv(ModeEnv, "")
	old := system
	system = func() store { return nil }
	t.Cleanup(func() { system = old })
}

// noValueIn fails when a value is anywhere in the keyring's folder.
func noValueIn(t *testing.T, values ...string) {
	t.Helper()
	_ = filepath.WalkDir(config.Home(), func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		b, _ := os.ReadFile(p)
		for _, v := range values {
			if strings.Contains(string(b), v) {
				t.Errorf("%s holds a value in plain text", p)
			}
		}
		if runtime.GOOS != "windows" {
			if st, _ := os.Stat(p); st.Mode().Perm()&0o077 != 0 {
				t.Errorf("%s is readable by others: %v", p, st.Mode())
			}
		}
		return nil
	})
}

func TestFileKeyring(t *testing.T) {
	home(t)
	if _, err := Get("anthropic"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("an empty keyring: %v", err)
	}
	where, err := Set("anthropic", "sk-ant-api03-very-secret")
	if err != nil || where != "encrypted file" {
		t.Fatalf("set: %q %v", where, err)
	}
	if _, err := Set("example-dev-sql", "p@ss w\"rd\n"); err != nil {
		t.Fatal(err)
	}
	if v, err := Get("example-dev-sql"); err != nil || v != "p@ss w\"rd\n" {
		t.Errorf("get: %q %v", v, err)
	}
	if _, err := Set("anthropic", "sk-ant-api03-replaced"); err != nil {
		t.Fatal(err)
	}
	if v, _ := Get("anthropic"); v != "sk-ant-api03-replaced" {
		t.Errorf("replace: %q", v)
	}
	if got := strings.Join(Names(), ","); got != "anthropic,example-dev-sql" {
		t.Errorf("names: %s", got)
	}
	noValueIn(t, "sk-ant-api03", "p@ss")
	if ok, err := Delete("anthropic"); !ok || err != nil {
		t.Errorf("delete: %v %v", ok, err)
	}
	if ok, _ := Delete("anthropic"); ok {
		t.Error("deleted twice")
	}
	if _, err := Get("anthropic"); !errors.Is(err, ErrNotFound) {
		t.Errorf("after delete: %v", err)
	}
	for _, bad := range []string{"", "../x", "a b", "-x", strings.Repeat("a", 65)} {
		if _, err := Set(bad, "v"); err == nil {
			t.Errorf("name %q accepted", bad)
		}
	}
	if _, err := Set("empty", ""); err == nil {
		t.Error("an empty value accepted")
	}
}

func TestDamagedFileIsAnError(t *testing.T) {
	home(t)
	if _, err := Set("a", "value-1"); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(keyPath(), make([]byte, 32), 0o600) // another key
	if _, err := Get("a"); err == nil || errors.Is(err, ErrNotFound) {
		t.Errorf("a keyring that cannot be read is not 'no key': %v", err)
	}
}

// fakeSecretTool stands in for secret-tool: it keeps what it is given on
// stdin and refuses a value on its command line.
type fakeSecretTool struct {
	keys map[string]string
	down bool
}

func (f *fakeSecretTool) run(_ context.Context, input, name string, args ...string) (string, error) {
	if name != "secret-tool" {
		return "", errors.New("not secret-tool")
	}
	if f.down {
		return "", errors.New("Cannot autolaunch D-Bus")
	}
	account := args[len(args)-1]
	switch args[0] {
	case "store":
		f.keys[account] = input
	case "lookup":
		v, ok := f.keys[account]
		if !ok {
			return "", errors.New("exit 1")
		}
		return v, nil
	case "clear":
		delete(f.keys, account)
	}
	return "", nil
}

func TestSecretService(t *testing.T) {
	home(t)
	f := &fakeSecretTool{keys: map[string]string{}}
	oldRun, oldLook := run, lookPath
	run, lookPath = f.run, func(string) (string, error) { return "/usr/bin/secret-tool", nil }
	t.Cleanup(func() { run, lookPath = oldRun, oldLook })
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path=/run/user/1/bus")
	system = func() store { return unixStore("linux") }

	if w, err := Set("anthropic", "sk-in-the-service"); err != nil || w != "secret-service" {
		t.Fatalf("set: %q %v", w, err)
	}
	if f.keys["anthropic"] != "sk-in-the-service" {
		t.Errorf("the service did not get it: %v", f.keys)
	}
	if v, err := Get("anthropic"); err != nil || v != "sk-in-the-service" {
		t.Errorf("get: %q %v", v, err)
	}
	ks, _ := List()
	if len(ks) != 1 || ks[0].Where != "secret-service" {
		t.Errorf("list: %+v", ks)
	}
	noValueIn(t, "sk-in-the-service")

	// the service is down: the key goes to the file, and is found there
	f.down = true
	if w, err := Set("other", "kept-in-the-file"); err != nil || !strings.HasPrefix(w, "encrypted file") {
		t.Fatalf("fallback: %q %v", w, err)
	}
	if v, err := Get("other"); err != nil || v != "kept-in-the-file" {
		t.Errorf("fallback get: %q %v", v, err)
	}
	f.down = false
	if ok, err := Delete("anthropic"); !ok || err != nil || len(f.keys) != 0 {
		t.Errorf("delete: %v %v %v", ok, err, f.keys)
	}

	// a forced file keyring never asks the service
	t.Setenv(ModeEnv, "file")
	if w, _ := Set("forced", "in-file"); w != "encrypted file" {
		t.Errorf("forced: %q", w)
	}
}

func TestUnixStoreNeedsABus(t *testing.T) {
	oldLook := lookPath
	lookPath = func(string) (string, error) { return "/usr/bin/x", nil }
	t.Cleanup(func() { lookPath = oldLook })
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")
	if unixStore("linux") != nil {
		t.Error("secret-service without a session bus")
	}
	if _, ok := unixStore("darwin").(keychain); !ok {
		t.Error("the Keychain on macOS")
	}
	if got := quoteSecurity(`a"b\c`); got != `"a\"b\\c"` {
		t.Errorf("quote: %s", got)
	}
}
