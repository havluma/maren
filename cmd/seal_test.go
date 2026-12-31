package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/havluma/maren/internal/keyring"
	"github.com/havluma/maren/internal/seal"
)

// A keyring key travels in the safe and opens into the friend's keyring,
// never into a file in plain text; its value is shown nowhere.
func TestSealCarriesKey(t *testing.T) {
	t.Setenv("MAREN_KEYRING", "file")
	const fake = "fake-lookout-token-0000"
	base := t.TempDir()
	homeA, homeB := filepath.Join(base, "a"), filepath.Join(base, "b")

	t.Setenv("MAREN_HOME", homeA)
	t.Setenv("MAREN_SEAL_NAME", "a")
	var out bytes.Buffer
	if err := sealInit(&out); err != nil {
		t.Fatal(err)
	}
	if err := sealAddKey("lookout-token"); err == nil {
		t.Fatal("a key the keyring does not hold was sealed")
	}
	if _, err := keyring.Set("lookout-token", fake); err != nil {
		t.Fatal(err)
	}
	if err := sealAddKey("lookout-token"); err != nil {
		t.Fatal(err)
	}
	if err := sealAddKey(sealKeyName); err == nil {
		t.Fatal("the machine's own safe key was sealed")
	}
	var list bytes.Buffer
	if err := sealList(&list); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, l := range strings.Split(list.String(), "\n") {
		f := strings.Fields(l)
		found = found || (len(f) >= 2 && f[0] == "lookout-token" && f[1] == "keyring")
	}
	if !found || strings.Contains(list.String(), fake) {
		t.Fatalf("list:\n%s", list.String())
	}
	keyA, _, _ := machineKey(false)

	t.Setenv("MAREN_HOME", homeB)
	keyB, _, err := machineKey(true)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("MAREN_HOME", homeA)
	rs, _ := loadSafeRecipients()
	rs = append(rs, seal.Recipient{Name: "b", Kind: seal.KindFriend, Key: keyB.PublicKey()})
	if err := resealAll(keyA, rs); err != nil {
		t.Fatal(err)
	}
	if err := saveSafeRecipients(rs); err != nil {
		t.Fatal(err)
	}
	b, err := readSafeBundle()
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("MAREN_HOME", homeB)
	if _, err := keyring.Get("lookout-token"); err == nil {
		t.Fatal("b had the key before the safe came")
	}
	if n, err := receiveSafe(b); err != nil || n != 1 {
		t.Fatalf("receive: %d %v", n, err)
	}
	var opened bytes.Buffer
	if err := sealOpen(&opened, keyB, nil, false); err != nil {
		t.Fatal(err)
	}
	if v, err := keyring.Get("lookout-token"); err != nil || v != fake {
		t.Fatalf("b's keyring: %v (value matches: %v)", err, v == fake)
	}
	if !strings.Contains(opened.String(), "opened into the keyring") || strings.Contains(opened.String(), fake) {
		t.Fatalf("open said:\n%s", opened.String())
	}
	// opened again: left as it is, unless --force.
	opened.Reset()
	if err := sealOpen(&opened, keyB, []string{"lookout-token"}, false); err != nil || !strings.Contains(opened.String(), "already in the keyring") {
		t.Fatalf("open again: %v\n%s", err, opened.String())
	}
	if err := sealOpen(&opened, keyB, []string{"lookout-token"}, true); err != nil {
		t.Fatal(err)
	}
	// no file on either machine holds the value in plain text.
	for _, h := range []string{homeA, homeB} {
		_ = filepath.WalkDir(h, func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				if c, _ := os.ReadFile(p); bytes.Contains(c, []byte(fake)) {
					t.Errorf("%s holds the value in plain text", p)
				}
			}
			return nil
		})
	}
}

// A safe made on one machine travels (as a bundle) to a second, opens there,
// and with the recovery phrase; nothing secret is shown on the way.
func TestSealTravels(t *testing.T) {
	t.Setenv("MAREN_KEYRING", "file")
	base := t.TempDir()
	homeA, homeB := filepath.Join(base, "a"), filepath.Join(base, "b")
	secret := filepath.Join(base, "login.json")
	if err := os.WriteFile(secret, []byte("s3cret-value"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("MAREN_HOME", homeA)
	t.Setenv("MAREN_SEAL_NAME", "a")
	var out bytes.Buffer
	if err := sealInit(&out); err != nil {
		t.Fatal(err)
	}
	var phrase string
	for _, l := range strings.Split(out.String(), "\n") {
		if strings.HasPrefix(l, "  ") {
			phrase = strings.TrimSpace(l)
		}
	}
	if err := sealAdd("test-login", secret, ""); err != nil {
		t.Fatal(err)
	}
	if err := sealAdd("gh-login", "", "gh auth login"); err != nil {
		t.Fatal(err)
	}
	if err := sealAdd("x", filepath.Join(homeA, "harbor", "f"), ""); err == nil {
		t.Fatal("a file in the harbor's folder was sealed")
	}
	keyA, _, _ := machineKey(false)

	// machine B makes its key; A adds it and re-seals (what seal send does).
	t.Setenv("MAREN_HOME", homeB)
	keyB, made, err := machineKey(true)
	if err != nil || !made {
		t.Fatal(err)
	}
	t.Setenv("MAREN_HOME", homeA)
	rs, _ := loadSafeRecipients()
	rs = append(rs, seal.Recipient{Name: "b", Kind: seal.KindFriend, Key: keyB.PublicKey()})
	if err := resealAll(keyA, rs); err != nil {
		t.Fatal(err)
	}
	if err := saveSafeRecipients(rs); err != nil {
		t.Fatal(err)
	}
	b, err := readSafeBundle()
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("MAREN_HOME", homeB)
	if n, err := receiveSafe(b); err != nil || n != 2 {
		t.Fatalf("receive: %d %v", n, err)
	}
	var list bytes.Buffer
	if err := sealList(&list); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(list.String(), "s3cret") || !strings.Contains(list.String(), "(this machine)") {
		t.Fatalf("list:\n%s", list.String())
	}
	os.Remove(secret)
	var opened bytes.Buffer
	if err := sealOpen(&opened, keyB, nil, false); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(secret); string(got) != "s3cret-value" {
		t.Fatalf("opened %q", got)
	}
	if strings.Contains(opened.String(), "s3cret") || !strings.Contains(opened.String(), "re-login needed: gh auth login") {
		t.Fatalf("open said:\n%s", opened.String())
	}

	// the recovery phrase opens it too; a mistyped one does not parse.
	rk, err := parseRecoveryPhrase(strings.ToUpper(phrase))
	if err != nil {
		t.Fatal(err)
	}
	os.Remove(secret)
	if err := sealOpen(&opened, rk, []string{"test-login"}, false); err != nil {
		t.Fatal(err)
	}
	bad := []byte(phrase)
	if bad[0] == 'a' {
		bad[0] = 'b'
	} else {
		bad[0] = 'a'
	}
	if _, err := parseRecoveryPhrase(string(bad)); err == nil {
		t.Fatal("a mistyped phrase was taken")
	}
}
