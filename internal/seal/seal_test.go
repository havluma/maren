package seal

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// keys are made fresh in memory for each test; nothing is stored.
func pair(t *testing.T, name, kind string) (Recipient, string) {
	t.Helper()
	k, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	return Recipient{Name: name, Kind: kind, Key: k.PublicKey(), By: "test", Date: "2026-11-17"}, EncodePrivate(k)
}

func mustKey(t *testing.T) (Recipient, string) {
	t.Helper()
	k, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	return Recipient{Name: "f", Kind: KindFriend, Key: k.PublicKey()}, EncodePrivate(k)
}

func TestRoundTrip(t *testing.T) {
	r, priv := mustKey(t)
	plain := []byte("a line that stands for the safe's content\n")
	sealed, err := Seal(plain, "ledger", []Recipient{r})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, plain) {
		t.Fatal("plain text visible in the sealed file")
	}
	k, err := ParsePrivate(priv)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Open(sealed, "ledger", k)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, plain) {
		t.Fatalf("got %q", got)
	}
	// empty content works too
	s2, err := Seal(nil, "empty", []Recipient{r})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := Open(s2, "empty", k); err != nil || len(got) != 0 {
		t.Fatalf("empty: %q %v", got, err)
	}
}

func TestSealedTwiceDiffers(t *testing.T) {
	r, _ := mustKey(t)
	a, _ := Seal([]byte("x"), "n", []Recipient{r})
	b, _ := Seal([]byte("x"), "n", []Recipient{r})
	if bytes.Equal(a, b) {
		t.Fatal("two seals of the same content are identical: file key or nonce reused")
	}
}

func TestWrongKeyFails(t *testing.T) {
	r, _ := mustKey(t)
	other, err := GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	sealed, _ := Seal([]byte("secret"), "n", []Recipient{r})
	if _, err := Open(sealed, "n", other); !errors.Is(err, ErrNotRecipient) {
		t.Fatalf("want ErrNotRecipient, got %v", err)
	}
	// a key that pretends: its id is listed, but the wrap was made for another key
	var sf sealedFile
	if err := json.Unmarshal(sealed, &sf); err != nil {
		t.Fatal(err)
	}
	sf.Wraps[0].ID = ID(other.PublicKey())
	forged, _ := json.Marshal(sf)
	if _, err := Open(forged, "n", other); !errors.Is(err, ErrOpen) {
		t.Fatalf("want ErrOpen, got %v", err)
	}
}

func TestSwappedNameFails(t *testing.T) {
	r, priv := mustKey(t)
	k, _ := ParsePrivate(priv)
	sealed, _ := Seal([]byte("marks"), "marks", []Recipient{r})
	if _, err := Open(sealed, "ledger", k); !errors.Is(err, ErrOpen) {
		t.Fatalf("opened under another name: %v", err)
	}
	// the name inside the header changed to match the caller's: the additional data no longer fits
	var sf sealedFile
	_ = json.Unmarshal(sealed, &sf)
	sf.Name = "ledger"
	moved, _ := json.Marshal(sf)
	if _, err := Open(moved, "ledger", k); !errors.Is(err, ErrOpen) {
		t.Fatalf("renamed file opened: %v", err)
	}
}

func TestSwappedRecipientListFails(t *testing.T) {
	r1, priv := mustKey(t)
	k, _ := ParsePrivate(priv)
	r2, _ := mustKey(t)
	sealed, _ := Seal([]byte("secret"), "n", []Recipient{r1})

	// the header says another list was used
	var sf sealedFile
	_ = json.Unmarshal(sealed, &sf)
	sf.RecipientsHash = RecipientsHash([]Recipient{r1, r2})
	swapped, _ := json.Marshal(sf)
	if _, err := Open(swapped, "n", k); !errors.Is(err, ErrOpen) {
		t.Fatalf("opened with a swapped list hash: %v", err)
	}
	// a caller that trusts a list refuses a file sealed to a different one
	if _, err := OpenWith(sealed, "n", k, []Recipient{r1, r2}); !errors.Is(err, ErrOpen) {
		t.Fatalf("OpenWith accepted another list: %v", err)
	}
	if got, err := OpenWith(sealed, "n", k, []Recipient{r1}); err != nil || string(got) != "secret" {
		t.Fatalf("OpenWith own list: %q %v", got, err)
	}
}

func TestWrapMovedBetweenFilesFails(t *testing.T) {
	r, priv := mustKey(t)
	k, _ := ParsePrivate(priv)
	a, _ := Seal([]byte("aaa"), "a", []Recipient{r})
	b, _ := Seal([]byte("bbb"), "b", []Recipient{r})
	var sa, sb sealedFile
	_ = json.Unmarshal(a, &sa)
	_ = json.Unmarshal(b, &sb)
	sb.Wraps = sa.Wraps // b's body with a's key wrap
	mix, _ := json.Marshal(sb)
	if _, err := Open(mix, "b", k); !errors.Is(err, ErrOpen) {
		t.Fatalf("swapped wrap opened: %v", err)
	}
}

func TestTamperedBodyFails(t *testing.T) {
	r, priv := mustKey(t)
	k, _ := ParsePrivate(priv)
	sealed, _ := Seal([]byte("secret"), "n", []Recipient{r})
	var sf sealedFile
	_ = json.Unmarshal(sealed, &sf)
	raw, _ := b64.DecodeString(sf.Body)
	raw[0] ^= 1
	sf.Body = b64.EncodeToString(raw)
	bad, _ := json.Marshal(sf)
	if _, err := Open(bad, "n", k); !errors.Is(err, ErrOpen) {
		t.Fatalf("tampered body opened: %v", err)
	}
	if _, err := Open([]byte("not json"), "n", k); !errors.Is(err, ErrFormat) {
		t.Fatalf("garbage: %v", err)
	}
}

func TestTwoRecipientsBothOpen(t *testing.T) {
	friend, _ := GenerateKey()
	recovery, _ := GenerateKey()
	rs := []Recipient{
		{Name: "pc", Kind: KindFriend, Key: friend.PublicKey()},
		{Name: "recovery", Kind: KindRecovery, Key: recovery.PublicKey()},
	}
	sealed, err := Seal([]byte("both"), "n", rs)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := Open(sealed, "n", friend); err != nil || string(got) != "both" {
		t.Fatalf("friend: %q %v", got, err)
	}
	if got, err := Open(sealed, "n", recovery); err != nil || string(got) != "both" {
		t.Fatalf("recovery: %q %v", got, err)
	}
	h, err := ReadHeader(sealed)
	if err != nil || len(h.IDs) != 2 || h.Name != "n" || h.RecipientsHash != RecipientsHash(rs) {
		t.Fatalf("header: %+v %v", h, err)
	}
	// the list's order does not matter
	if RecipientsHash(rs) != RecipientsHash([]Recipient{rs[1], rs[0]}) {
		t.Fatal("hash depends on order")
	}
}

func TestSealRefusals(t *testing.T) {
	r, _ := mustKey(t)
	if _, err := Seal([]byte("x"), "n", nil); err == nil {
		t.Error("no recipients accepted")
	}
	if _, err := Seal([]byte("x"), "../n", []Recipient{r}); err == nil {
		t.Error("bad name accepted")
	}
	if _, err := Seal([]byte("x"), "n", []Recipient{r, r}); err == nil {
		t.Error("same recipient twice accepted")
	}
	bad := r
	bad.Kind = "boss"
	if _, err := Seal([]byte("x"), "n", []Recipient{bad}); err == nil {
		t.Error("bad kind accepted")
	}
}

func TestFingerprint(t *testing.T) {
	r, _ := mustKey(t)
	fp := Fingerprint(r.Key)
	if len(fp) != 32+7 || strings.Count(fp, "-") != 7 {
		t.Fatalf("fingerprint shape: %q", fp)
	}
	if strings.ReplaceAll(fp, "-", "")[:16] != ID(r.Key) {
		t.Fatal("id is not the start of the fingerprint")
	}
	if fp != Fingerprint(r.Key) {
		t.Fatal("not stable")
	}
	r2, _ := mustKey(t)
	if fp == Fingerprint(r2.Key) {
		t.Fatal("two keys, one fingerprint")
	}
}

func TestKeyEncoding(t *testing.T) {
	k, _ := GenerateKey()
	k2, err := ParsePrivate(EncodePrivate(k))
	if err != nil || !k.Equal(k2) {
		t.Fatalf("private round trip: %v", err)
	}
	p, err := ParsePublic(EncodePublic(k.PublicKey()))
	if err != nil || !p.Equal(k.PublicKey()) {
		t.Fatalf("public round trip: %v", err)
	}
	if _, err := ParsePrivate("%%%"); err == nil {
		t.Error("garbage private key accepted")
	}
	if _, err := ParsePublic("AAAA"); err == nil {
		t.Error("short public key accepted")
	}
}

func TestRecipientsFile(t *testing.T) {
	a, _ := pair(t, "pc-one", KindFriend)
	b, _ := pair(t, "recovery", KindRecovery)
	data, err := WriteRecipients([]Recipient{a, b})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(string(data)), "private") {
		t.Fatal("the list mentions private keys")
	}
	got, err := ReadRecipients(data)
	if err != nil || len(got) != 2 {
		t.Fatalf("read: %v %d", err, len(got))
	}
	if RecipientsHash(got) != RecipientsHash([]Recipient{a, b}) {
		t.Fatal("hash changed in a round trip")
	}
	byName := map[string]Recipient{}
	for _, r := range got {
		byName[r.Name] = r
	}
	if byName["pc-one"].Kind != KindFriend || byName["recovery"].Kind != KindRecovery || byName["pc-one"].By != "test" || byName["pc-one"].Date != "2026-11-17" {
		t.Fatalf("fields lost: %+v", byName)
	}

	// a file sealed to the list read back opens with the original key
	k, _ := GenerateKey()
	rs := []Recipient{{Name: "x", Kind: KindFriend, Key: k.PublicKey()}}
	d2, _ := WriteRecipients(rs)
	list, _ := ReadRecipients(d2)
	sealed, err := Seal([]byte("hi"), "n", list)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := OpenWith(sealed, "n", k, list); err != nil || string(got) != "hi" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestReadRecipientsRefuses(t *testing.T) {
	a, _ := pair(t, "a", KindFriend)
	good, _ := WriteRecipients([]Recipient{a})
	cases := map[string]string{
		"version":     strings.Replace(string(good), "version = 1", "version = 9", 1),
		"kind":        strings.Replace(string(good), `kind = "friend"`, `kind = "boss"`, 1),
		"fingerprint": strings.Replace(string(good), "fingerprint = \""+Fingerprint(a.Key)[:4], "fingerprint = \"0000", 1),
		"not toml":    "[[[",
	}
	for name, in := range cases {
		if in == string(good) {
			t.Fatalf("%s: case did not change the text", name)
		}
		if _, err := ReadRecipients([]byte(in)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	twice := string(good) + strings.SplitN(string(good), "\n\n", 2)[0]
	_ = twice
	dup, _ := WriteRecipients([]Recipient{a})
	dup = append(dup, []byte("\n[[recipient]]\nname = \"again\"\nkind = \"friend\"\nkey = \""+EncodePublic(a.Key)+"\"\n")...)
	if _, err := ReadRecipients(dup); err == nil {
		t.Error("same key twice accepted")
	}
}
