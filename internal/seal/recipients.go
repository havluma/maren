package seal

import (
	"bytes"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

// recipientsFile is sealed/recipients.toml: public and plain, safe to read on GitHub.
type recipientsFile struct {
	Version   int              `toml:"version"`
	Recipient []recipientEntry `toml:"recipient"`
}

type recipientEntry struct {
	Name        string `toml:"name"`
	Kind        string `toml:"kind"`
	Key         string `toml:"key"`
	Fingerprint string `toml:"fingerprint"`
	AddedBy     string `toml:"added_by,omitempty"`
	Added       string `toml:"added,omitempty"`
}

// WriteRecipients writes the recipient list as TOML, sorted by id.
func WriteRecipients(rs []Recipient) ([]byte, error) {
	f := recipientsFile{Version: Version}
	sorted := append([]Recipient(nil), rs...)
	for _, r := range sorted {
		if r.Key == nil {
			return nil, errors.New("seal: recipient without a key")
		}
	}
	sort.Slice(sorted, func(i, j int) bool { return ID(sorted[i].Key) < ID(sorted[j].Key) })
	for _, r := range sorted {
		f.Recipient = append(f.Recipient, recipientEntry{
			Name: r.Name, Kind: r.Kind, Key: EncodePublic(r.Key), Fingerprint: Fingerprint(r.Key),
			AddedBy: r.By, Added: r.Date,
		})
	}
	var buf bytes.Buffer
	buf.WriteString("# Public keys of those who can open this vessel's sealed files. No secrets here.\n")
	if err := toml.NewEncoder(&buf).Encode(f); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ReadRecipients reads a recipient list and checks it: known version, kind friend or recovery,
// valid keys, fingerprints that match their keys, no key twice.
func ReadRecipients(data []byte) ([]Recipient, error) {
	var f recipientsFile
	if _, err := toml.Decode(string(data), &f); err != nil {
		return nil, fmt.Errorf("seal: recipients: %w", err)
	}
	if f.Version != Version {
		return nil, fmt.Errorf("seal: recipients: unknown version %d", f.Version)
	}
	var out []Recipient
	seen := map[string]bool{}
	for i, e := range f.Recipient {
		if strings.TrimSpace(e.Name) == "" {
			return nil, fmt.Errorf("seal: recipients: entry %d has no name", i+1)
		}
		if e.Kind != KindFriend && e.Kind != KindRecovery {
			return nil, fmt.Errorf("seal: recipients: %s: kind must be friend or recovery, not %q", e.Name, e.Kind)
		}
		k, err := ParsePublic(e.Key)
		if err != nil {
			return nil, fmt.Errorf("seal: recipients: %s: %w", e.Name, err)
		}
		if e.Fingerprint != "" && e.Fingerprint != Fingerprint(k) {
			return nil, fmt.Errorf("seal: recipients: %s: fingerprint does not match its key", e.Name)
		}
		id := ID(k)
		if seen[id] {
			return nil, fmt.Errorf("seal: recipients: %s: key listed twice", e.Name)
		}
		seen[id] = true
		out = append(out, Recipient{Name: e.Name, Kind: e.Kind, Key: k, By: e.AddedBy, Date: e.Added})
	}
	return out, nil
}
