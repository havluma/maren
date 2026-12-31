// Package seal is the vessel's safe: files sealed to a list of recipients, so that any
// holder of one recipient's private key can open them, and nobody else.
//
// The format is specified in the vessel repo's FORMAT.md ("Sealed files (the safe)"); this
// package is one implementation of it. It uses only the standard library.
//
// Nothing here stores a private key: the caller gets it from the host keyring, a key file or a
// recovery phrase, and passes it in.
package seal

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Version is the format version, part of every additional-data string.
const Version = 1

const (
	kdfInfo = "vessel-seal-v1"
	aadHead = "vessel-seal/1"
	algName = "x25519-hkdf-sha256-aes256gcm"
)

var (
	// ErrNotRecipient: the key is valid but the file was not sealed to it.
	ErrNotRecipient = errors.New("seal: this key is not a recipient of the file")
	// ErrOpen: the file did not open (wrong key, or the file, its name or its recipient list was changed).
	ErrOpen = errors.New("seal: cannot open (wrong key, or the file was changed)")
	// ErrFormat: the bytes are not a sealed file of this version.
	ErrFormat = errors.New("seal: not a sealed file of a known version")
)

var nameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

// ValidName reports whether name can be the name of a sealed file (sealed/<name>.sealed).
func ValidName(name string) bool { return len(name) <= 100 && nameRe.MatchString(name) }

var b64 = base64.StdEncoding

// Recipient kinds.
const (
	KindFriend   = "friend"
	KindRecovery = "recovery"
)

// Recipient is a public key a file can be sealed to. Public keys only, never private ones.
type Recipient struct {
	Name string // a human name: the friend's name, or "recovery"
	Kind string // KindFriend or KindRecovery
	Key  *ecdh.PublicKey
	By   string // who added it (free text, optional)
	Date string // when, YYYY-MM-DD (optional)
}

// GenerateKey makes a new X25519 key pair for opening. The private half must be kept by the
// caller (keyring, key file, recovery phrase) and never put in a vessel.
func GenerateKey() (*ecdh.PrivateKey, error) { return ecdh.X25519().GenerateKey(rand.Reader) }

// EncodePrivate writes a private key as base64 text (for a keyring entry or a key file).
func EncodePrivate(k *ecdh.PrivateKey) string { return b64.EncodeToString(k.Bytes()) }

// ParsePrivate reads what EncodePrivate wrote.
func ParsePrivate(s string) (*ecdh.PrivateKey, error) {
	raw, err := b64.DecodeString(strings.TrimSpace(s))
	if err != nil {
		return nil, fmt.Errorf("seal: private key is not base64: %w", err)
	}
	k, err := ecdh.X25519().NewPrivateKey(raw)
	if err != nil {
		return nil, fmt.Errorf("seal: private key: %w", err)
	}
	return k, nil
}

// EncodePublic writes a public key as base64 text.
func EncodePublic(k *ecdh.PublicKey) string { return b64.EncodeToString(k.Bytes()) }

// ParsePublic reads what EncodePublic wrote.
func ParsePublic(s string) (*ecdh.PublicKey, error) {
	raw, err := b64.DecodeString(strings.TrimSpace(s))
	if err != nil {
		return nil, fmt.Errorf("seal: public key is not base64: %w", err)
	}
	k, err := ecdh.X25519().NewPublicKey(raw)
	if err != nil {
		return nil, fmt.Errorf("seal: public key: %w", err)
	}
	return k, nil
}

// fingerprintHex is the first 16 bytes of SHA-256 of the raw public key, as 32 lowercase hex digits.
func fingerprintHex(pub *ecdh.PublicKey) string {
	sum := sha256.Sum256(pub.Bytes())
	return hex.EncodeToString(sum[:16])
}

// Fingerprint is what people compare on two screens: 32 hex digits in groups of four
// ("a1b2-c3d4-..."), from the public key alone.
func Fingerprint(pub *ecdh.PublicKey) string {
	h := fingerprintHex(pub)
	parts := make([]string, 0, 8)
	for i := 0; i < len(h); i += 4 {
		parts = append(parts, h[i:i+4])
	}
	return strings.Join(parts, "-")
}

// ID is the short id a file's header uses for a recipient: the first 16 hex digits of the
// fingerprint.
func ID(pub *ecdh.PublicKey) string { return fingerprintHex(pub)[:16] }

// RecipientsHash is the hash of a recipient list as it enters the additional data: SHA-256
// (lowercase hex) of the lines "<id> <kind> <base64 public key>\n", sorted by id. Names and
// dates are not in it, so renaming a friend does not change it.
func RecipientsHash(rs []Recipient) string {
	lines := make([]string, 0, len(rs))
	for _, r := range rs {
		lines = append(lines, ID(r.Key)+" "+r.Kind+" "+EncodePublic(r.Key)+"\n")
	}
	sort.Strings(lines)
	sum := sha256.Sum256([]byte(strings.Join(lines, "")))
	return hex.EncodeToString(sum[:])
}

// sealedFile is the sealed file on disk: JSON, so any runner can read it.
type sealedFile struct {
	Seal           int    `json:"vessel_seal"`
	Alg            string `json:"alg"`
	Name           string `json:"name"`
	RecipientsHash string `json:"recipients_hash"`
	Wraps          []wrap `json:"wraps"`
	Nonce          string `json:"nonce"`
	Body           string `json:"body"`
}

type wrap struct {
	ID      string `json:"id"`
	Eph     string `json:"eph"`
	Nonce   string `json:"nonce"`
	Wrapped string `json:"wrapped"`
}

func bodyAAD(name, hash string) []byte { return []byte(aadHead + "\n" + name + "\n" + hash) }

func wrapAAD(name, hash, id string) []byte {
	return []byte(aadHead + "\n" + name + "\n" + hash + "\n" + id)
}

func wrapKey(shared, ephPub, recPub []byte, id string) ([]byte, error) {
	salt := append(append([]byte{}, ephPub...), recPub...)
	return hkdf.Key(sha256.New, shared, salt, kdfInfo+" "+id, 32)
}

func gcm(key []byte) (cipher.AEAD, error) {
	blk, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(blk)
}

// Seal locks plain under a fresh file key, and wraps that key for every recipient. name is the
// file's name (sealed/<name>.sealed) and is bound into the seal, as is the recipient list.
func Seal(plain []byte, name string, recipients []Recipient) ([]byte, error) {
	if !ValidName(name) {
		return nil, fmt.Errorf("seal: bad file name %q", name)
	}
	if len(recipients) == 0 {
		return nil, errors.New("seal: no recipients")
	}
	seen := map[string]bool{}
	for _, r := range recipients {
		if r.Key == nil {
			return nil, errors.New("seal: recipient without a key")
		}
		if r.Kind != KindFriend && r.Kind != KindRecovery {
			return nil, fmt.Errorf("seal: recipient %s: kind must be friend or recovery", r.Name)
		}
		id := ID(r.Key)
		if seen[id] {
			return nil, fmt.Errorf("seal: recipient %s twice", id)
		}
		seen[id] = true
	}
	hash := RecipientsHash(recipients)

	fileKey := make([]byte, 32)
	if _, err := rand.Read(fileKey); err != nil {
		return nil, err
	}
	aead, err := gcm(fileKey)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	sf := sealedFile{
		Seal: Version, Alg: algName, Name: name, RecipientsHash: hash,
		Nonce: b64.EncodeToString(nonce),
		Body:  b64.EncodeToString(aead.Seal(nil, nonce, plain, bodyAAD(name, hash))),
	}
	sorted := append([]Recipient(nil), recipients...)
	sort.Slice(sorted, func(i, j int) bool { return ID(sorted[i].Key) < ID(sorted[j].Key) })
	for _, r := range sorted {
		id := ID(r.Key)
		eph, err := GenerateKey()
		if err != nil {
			return nil, err
		}
		shared, err := eph.ECDH(r.Key)
		if err != nil {
			return nil, err
		}
		wk, err := wrapKey(shared, eph.PublicKey().Bytes(), r.Key.Bytes(), id)
		if err != nil {
			return nil, err
		}
		wa, err := gcm(wk)
		if err != nil {
			return nil, err
		}
		wn := make([]byte, wa.NonceSize())
		if _, err := rand.Read(wn); err != nil {
			return nil, err
		}
		sf.Wraps = append(sf.Wraps, wrap{
			ID:      id,
			Eph:     EncodePublic(eph.PublicKey()),
			Nonce:   b64.EncodeToString(wn),
			Wrapped: b64.EncodeToString(wa.Seal(nil, wn, fileKey, wrapAAD(name, hash, id))),
		})
	}
	return json.MarshalIndent(sf, "", " ")
}

func parse(sealed []byte) (sealedFile, error) {
	var sf sealedFile
	if err := json.Unmarshal(sealed, &sf); err != nil {
		return sf, ErrFormat
	}
	if sf.Seal != Version || sf.Alg != algName {
		return sf, ErrFormat
	}
	return sf, nil
}

// Header is what a sealed file shows without opening it.
type Header struct {
	Name           string
	RecipientsHash string
	IDs            []string // the recipients' ids
}

// ReadHeader reads the public part of a sealed file.
func ReadHeader(sealed []byte) (Header, error) {
	sf, err := parse(sealed)
	if err != nil {
		return Header{}, err
	}
	h := Header{Name: sf.Name, RecipientsHash: sf.RecipientsHash}
	for _, w := range sf.Wraps {
		h.IDs = append(h.IDs, w.ID)
	}
	return h, nil
}

// Open opens a sealed file with a recipient's private key. name must be the name it was sealed
// under; a file renamed or moved, or with its recipient list changed, does not open.
func Open(sealed []byte, name string, priv *ecdh.PrivateKey) ([]byte, error) {
	sf, err := parse(sealed)
	if err != nil {
		return nil, err
	}
	if sf.Name != name {
		return nil, ErrOpen
	}
	id := ID(priv.PublicKey())
	var mine *wrap
	for i := range sf.Wraps {
		if sf.Wraps[i].ID == id {
			mine = &sf.Wraps[i]
			break
		}
	}
	if mine == nil {
		return nil, ErrNotRecipient
	}
	eph, err := ParsePublic(mine.Eph)
	if err != nil {
		return nil, ErrFormat
	}
	wn, err1 := b64.DecodeString(mine.Nonce)
	wrapped, err2 := b64.DecodeString(mine.Wrapped)
	nonce, err3 := b64.DecodeString(sf.Nonce)
	body, err4 := b64.DecodeString(sf.Body)
	if err := errors.Join(err1, err2, err3, err4); err != nil {
		return nil, ErrFormat
	}
	shared, err := priv.ECDH(eph)
	if err != nil {
		return nil, ErrOpen
	}
	wk, err := wrapKey(shared, eph.Bytes(), priv.PublicKey().Bytes(), id)
	if err != nil {
		return nil, ErrOpen
	}
	wa, err := gcm(wk)
	if err != nil || len(wn) != wa.NonceSize() {
		return nil, ErrOpen
	}
	fileKey, err := wa.Open(nil, wn, wrapped, wrapAAD(sf.Name, sf.RecipientsHash, id))
	if err != nil {
		return nil, ErrOpen
	}
	aead, err := gcm(fileKey)
	if err != nil || len(nonce) != aead.NonceSize() {
		return nil, ErrOpen
	}
	plain, err := aead.Open(nil, nonce, body, bodyAAD(sf.Name, sf.RecipientsHash))
	if err != nil {
		return nil, ErrOpen
	}
	return plain, nil
}

// OpenWith is Open, and also requires that the file was sealed to exactly this recipient list
// (the one the caller trusts). Use it when the list comes from somewhere the caller has checked.
func OpenWith(sealed []byte, name string, priv *ecdh.PrivateKey, list []Recipient) ([]byte, error) {
	h, err := ReadHeader(sealed)
	if err != nil {
		return nil, err
	}
	if h.RecipientsHash != RecipientsHash(list) {
		return nil, ErrOpen
	}
	return Open(sealed, name, priv)
}
