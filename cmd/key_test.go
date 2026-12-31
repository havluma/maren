package cmd

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/havluma/maren/internal/keyring"
)

func keyHome(t *testing.T) {
	t.Helper()
	sagaHome(t)
	t.Setenv("MAREN_KEYRING", "file")
	for _, v := range []string{"MAREN_SESSION", "MAREN_CHORE", "MAREN_ISLAND", "MAREN_INTERNAL", "MAREN_IN_CONSOLE"} {
		t.Setenv(v, "")
	}
	t.Cleanup(func() { keyStdin, keyNamesOnly = false, false })
}

func stdinWith(t *testing.T, s string) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.WriteString(s)
	w.Close()
	old := os.Stdin
	os.Stdin = r
	t.Cleanup(func() { os.Stdin = old })
}

// A key goes in from a pipe; list shows its name, never its value.
func TestKeySetAndList(t *testing.T) {
	keyHome(t)
	stdinWith(t, "sk-ant-api03-from-the-pipe\n")
	keyStdin = true
	out := captureAll(t, func() {
		if err := keySetCmd.RunE(keySetCmd, []string{"anthropic"}); err != nil {
			t.Error(err)
		}
		if err := keyListCmd.RunE(keyListCmd, nil); err != nil {
			t.Error(err)
		}
	})
	if v, err := keyring.Get("anthropic"); err != nil || v != "sk-ant-api03-from-the-pipe" {
		t.Errorf("kept: %q %v", v, err)
	}
	if strings.Contains(out, "from-the-pipe") || !strings.Contains(out, "anthropic") {
		t.Errorf("what was shown:\n%s", out)
	}
	keyNamesOnly = true
	if got := captureStdout(t, func() { _ = keyListCmd.RunE(keyListCmd, nil) }); got != "anthropic\n" {
		t.Errorf("names: %q", got)
	}
}

// An agent never handles a key's value, nor removes one.
func TestKeyRefusedFromAgents(t *testing.T) {
	keyHome(t)
	if _, err := keyring.Set("anthropic", "sk-kept"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MAREN_SESSION", "harbor/harbor")
	stdinWith(t, "sk-from-an-agent\n")
	keyStdin = true
	if err := keySetCmd.RunE(keySetCmd, []string{"anthropic"}); err == nil {
		t.Error("an agent set a key")
	}
	if err := keyRmCmd.RunE(keyRmCmd, []string{"anthropic"}); err == nil {
		t.Error("an agent removed a key")
	}
	if v, _ := keyring.Get("anthropic"); v != "sk-kept" {
		t.Errorf("the key changed: %q", v)
	}
}

// A machine needs the oar's key; a friend lacking it shows it.
func TestNeededKeys(t *testing.T) {
	if got := strings.Join(neededKeys("vant"), ","); got != "anthropic" {
		t.Errorf("vant needs: %s", got)
	}
	if got := strings.Join(missingKeys([]string{"anthropic", "x"}, []string{"anthropic", "other"}), ","); got != "x" {
		t.Errorf("missing: %s", got)
	}
}

// Execute marks everything after the start as maren's own call
// (MAREN_INTERNAL); who started it is read before that (readOrigin), so the captain
// in a terminal is still the captain for key set and gate yes.
func TestCallerIsReadBeforeExecuteMarksItself(t *testing.T) {
	keyHome(t)
	t.Cleanup(func() { launchOrigin, launchOriginSet = "", false })
	readOrigin()
	t.Setenv("MAREN_INTERNAL", "1") // what Execute does next
	if !keyByUser() {
		t.Error("the captain is taken for maren itself")
	}
	t.Setenv("MAREN_INTERNAL", "")
	t.Setenv("MAREN_SESSION", "harbor/harbor")
	readOrigin()
	t.Setenv("MAREN_INTERNAL", "1")
	if keyByUser() {
		t.Error("the harbor is taken for the captain")
	}
}

// A machine without the oar's key says so plainly; ANTHROPIC_API_KEY
// counts as the key (the oar's fallback).
func TestNoAnthropicKeyIsSaid(t *testing.T) {
	need := []string{"anthropic", "example-dev-sql"}
	got := keyLines(need, nil, false)
	if len(got) != 2 || !strings.Contains(got[0], "no anthropic key or login: the roles on the oar cannot start") || !strings.Contains(got[1], "example-dev-sql") {
		t.Errorf("nothing there: %q", got)
	}
	if got := keyLines(need, nil, true); len(got) != 1 || strings.Contains(got[0], "anthropic") {
		t.Errorf("ANTHROPIC_API_KEY set: %q", got)
	}
	if got := keyLines(need, need, false); len(got) != 0 {
		t.Errorf("all there: %q", got)
	}

	keyHome(t)

	// the oar's own subscription login is a way in without any key
	t.Setenv("ANTHROPIC_API_KEY", "")
	auth := filepath.Join(t.TempDir(), "auth.json")
	t.Setenv("OAR_AUTH_FILE", auth)
	if oarOtherwise() {
		t.Error("no login, no ANTHROPIC_API_KEY: no other way in")
	}
	if err := os.WriteFile(auth, []byte(`{"anthropic":{"type":"oauth","access":"at-secret-1","refresh":"rt-secret-1","expires":4102444800000}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if !oarOtherwise() {
		t.Error("the oar's login is not seen")
	}
}

// captureAll is what f prints on stdout and stderr: what the model sees.
func captureAll(t *testing.T, f func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	oldOut, oldErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = w, w
	done := make(chan string)
	go func() {
		b, _ := io.ReadAll(r)
		done <- string(b)
	}()
	f()
	_ = w.Close()
	os.Stdout, os.Stderr = oldOut, oldErr
	return <-done
}

func TestSealRunGivesKeyToChildOnly(t *testing.T) {
	keyHome(t)
	if os.Getenv("MAREN_TEST_CHILD") == "1" {
		if os.Getenv("SEAL_TEST_VAR") != "s3cret-value" {
			os.Exit(7)
		}
		os.Exit(3)
	}
	if _, err := keyring.Set("run-test", "s3cret-value"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MAREN_TEST_CHILD", "1")
	argv := []string{os.Args[0], "-test.run=^TestSealRunGivesKeyToChildOnly$"}
	code, err := runWithKey("run-test", "SEAL_TEST_VAR", argv)
	if err != nil || code != 3 {
		t.Fatalf("code %d, err %v (7: the child did not get the value)", code, err)
	}
	if os.Getenv("SEAL_TEST_VAR") != "" {
		t.Fatal("the value leaked into this process")
	}
	_, err = runWithKey("no-such-key", "X", argv)
	if err == nil || !strings.Contains(err.Error(), "maren seal set no-such-key") {
		t.Fatalf("a missing key should say how to set it: %v", err)
	}
}
