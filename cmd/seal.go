package cmd

import (
	"bytes"
	"crypto/ecdh"
	"crypto/sha256"
	"encoding/base32"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/havluma/maren/internal/config"
	"github.com/havluma/maren/internal/hosts"
	"github.com/havluma/maren/internal/keyring"
	"github.com/havluma/maren/internal/seal"
	"github.com/havluma/oar"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

// The safe: secrets (logins first) sealed to this machine's key, the other
// friends' keys and the captain's recovery key (internal/seal). It lives in
// ~/.maren/safe, never in the harbor's folder and never on GitHub: it
// travels friend to friend only (maren seal send). The machine's private key
// is kept in the keyring (the system's secret store); the recovery key is
// shown once as a phrase and kept nowhere.

const sealKeyName = "seal-key"

func safeDir() string        { return filepath.Join(config.Home(), "safe") }
func safeRecipients() string { return filepath.Join(safeDir(), "recipients.toml") }
func safeIndex() string      { return filepath.Join(safeDir(), "index.toml") }
func safeSealed(name string) string {
	return filepath.Join(safeDir(), "sealed", name+".sealed")
}

// safeEntry is one thing in the safe: a sealed file and where it belongs,
// a sealed keyring key (kind "key": it opens into the keyring under its
// name, never to a file), or a login that cannot travel (bound to this
// machine): re-login needed.
type safeEntry struct {
	Name    string `toml:"name"`
	Kind    string `toml:"kind,omitempty"`    // "": a file; entryKey: a keyring key
	Path    string `toml:"path,omitempty"`    // where it is opened to; "~/" = the user's home
	Relogin string `toml:"relogin,omitempty"` // how to log in again where it cannot travel
	Added   string `toml:"added,omitempty"`
}

type safeIndexFile struct {
	Entry []safeEntry `toml:"entry"`
}

// entryKey is the kind of an entry that is a keyring key.
const entryKey = "key"

func loadSafeIndex() ([]safeEntry, error) {
	b, err := os.ReadFile(safeIndex())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var f safeIndexFile
	if _, err := toml.Decode(string(b), &f); err != nil {
		return nil, fmt.Errorf("safe index: %w", err)
	}
	return f.Entry, nil
}

func saveSafeIndex(es []safeEntry) error {
	sort.Slice(es, func(i, j int) bool { return es[i].Name < es[j].Name })
	var buf bytes.Buffer
	buf.WriteString("# What the safe holds and where it belongs. Names and paths only, no secrets.\n")
	if err := toml.NewEncoder(&buf).Encode(safeIndexFile{Entry: es}); err != nil {
		return err
	}
	return writeSafeFile(safeIndex(), buf.Bytes())
}

func writeSafeFile(p string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

func loadSafeRecipients() ([]seal.Recipient, error) {
	b, err := os.ReadFile(safeRecipients())
	if errors.Is(err, os.ErrNotExist) {
		return nil, errors.New("there is no safe here yet: maren seal init (first machine), or maren seal send <this friend> from one that has it")
	}
	if err != nil {
		return nil, err
	}
	return seal.ReadRecipients(b)
}

func saveSafeRecipients(rs []seal.Recipient) error {
	b, err := seal.WriteRecipients(rs)
	if err != nil {
		return err
	}
	return writeSafeFile(safeRecipients(), b)
}

// machineKey is this machine's private key, from the keyring; made when
// missing and create is set.
func machineKey(create bool) (*ecdh.PrivateKey, bool, error) {
	if v, err := keyring.Get(sealKeyName); err == nil {
		k, err := seal.ParsePrivate(v)
		return k, false, err
	} else if !errors.Is(err, keyring.ErrNotFound) || !create {
		return nil, false, fmt.Errorf("this machine has no safe key (maren seal key makes one): %w", err)
	}
	k, err := seal.GenerateKey()
	if err != nil {
		return nil, false, err
	}
	if _, err := keyring.Set(sealKeyName, seal.EncodePrivate(k)); err != nil {
		return nil, false, err
	}
	return k, true, nil
}

func machineName() string {
	if n := os.Getenv("MAREN_SEAL_NAME"); n != "" {
		return n
	}
	h, _ := os.Hostname()
	if h == "" {
		h = "this machine"
	}
	return strings.ToLower(h)
}

// The recovery phrase: the recovery key's 32 bytes and a 2-byte check, in
// base32, in groups of five. Typed back by hand, so dashes, spaces and case
// do not matter.
var phraseEnc = base32.StdEncoding.WithPadding(base32.NoPadding)

func recoveryPhrase(k *ecdh.PrivateKey) string {
	raw := k.Bytes()
	sum := sha256.Sum256(raw)
	s := strings.ToLower(phraseEnc.EncodeToString(append(append([]byte{}, raw...), sum[:2]...)))
	var parts []string
	for len(s) > 5 {
		parts, s = append(parts, s[:5]), s[5:]
	}
	return strings.Join(append(parts, s), "-")
}

func parseRecoveryPhrase(p string) (*ecdh.PrivateKey, error) {
	p = strings.ToUpper(strings.NewReplacer("-", "", " ", "", "\t", "", "\r", "", "\n", "").Replace(p))
	raw, err := phraseEnc.DecodeString(p)
	if err != nil || len(raw) != 34 {
		return nil, errors.New("that is not a recovery phrase (check for a mistyped letter)")
	}
	sum := sha256.Sum256(raw[:32])
	if !bytes.Equal(sum[:2], raw[32:]) {
		return nil, errors.New("the recovery phrase does not add up (a letter is mistyped)")
	}
	return ecdh.X25519().NewPrivateKey(raw[:32])
}

// sealInit makes a new safe: this machine's key and a recovery key, whose
// phrase goes to w once and nowhere else.
func sealInit(w io.Writer) error {
	if _, err := os.Stat(safeRecipients()); err == nil {
		return errors.New("there is a safe here already (maren seal list)")
	}
	mk, _, err := machineKey(true)
	if err != nil {
		return err
	}
	rk, err := seal.GenerateKey()
	if err != nil {
		return err
	}
	today := time.Now().Format("2006-01-02")
	rs := []seal.Recipient{
		{Name: machineName(), Kind: seal.KindFriend, Key: mk.PublicKey(), By: "seal init", Date: today},
		{Name: "recovery", Kind: seal.KindRecovery, Key: rk.PublicKey(), By: "seal init", Date: today},
	}
	if err := saveSafeRecipients(rs); err != nil {
		return err
	}
	if err := saveSafeIndex(nil); err != nil {
		return err
	}
	fmt.Fprintf(w, "A new safe, sealed to %s and to a recovery key.\n\n", machineName())
	fmt.Fprintf(w, "Your recovery phrase (shown this once, kept nowhere; write it on paper):\n\n  %s\n\n", recoveryPhrase(rk))
	fmt.Fprintln(w, "With it, any machine opens the safe: maren seal open --all --recovery")
	return nil
}

// homePath writes p with "~/" for the user's home, so it opens on another machine.
func homePath(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	if h, err := os.UserHomeDir(); err == nil {
		if rel, err := filepath.Rel(h, abs); err == nil && !strings.HasPrefix(rel, "..") {
			return "~/" + filepath.ToSlash(rel)
		}
	}
	return abs
}

func expandHome(p string) string {
	if strings.HasPrefix(p, "~/") {
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, filepath.FromSlash(p[2:]))
		}
	}
	return p
}

// insideHarbor: secrets never go into (or come out to) the harbor's folder, which syncs.
func insideHarbor(p string) bool {
	abs, err := filepath.Abs(p)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(harborDir(), abs)
	return err == nil && !strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel)
}

func upsertEntry(es []safeEntry, e safeEntry) []safeEntry {
	for i := range es {
		if es[i].Name == e.Name {
			es[i] = e
			return es
		}
	}
	return append(es, e)
}

// sealAdd seals the file at path under name (or, with relogin, notes a login
// that cannot travel).
func sealAdd(name, path, relogin string) error {
	if !seal.ValidName(name) {
		return fmt.Errorf("%q is not a name for the safe: lowercase letters, digits, . _ -", name)
	}
	rs, err := loadSafeRecipients()
	if err != nil {
		return err
	}
	es, err := loadSafeIndex()
	if err != nil {
		return err
	}
	e := safeEntry{Name: name, Added: time.Now().Format("2006-01-02")}
	if relogin != "" {
		e.Relogin = relogin
		_ = os.Remove(safeSealed(name))
		return saveSafeIndex(upsertEntry(es, e))
	}
	if insideHarbor(path) {
		return errors.New("that file is in the harbor's folder, which syncs: a secret never lives there")
	}
	plain, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	sealed, err := seal.Seal(plain, name, rs)
	if err != nil {
		return err
	}
	if err := writeSafeFile(safeSealed(name), sealed); err != nil {
		return err
	}
	e.Path = homePath(path)
	return saveSafeIndex(upsertEntry(es, e))
}

// sealAddKey seals the keyring key of name under the same name: on a friend
// it opens into that friend's keyring. The value goes from the keyring into
// the seal and nowhere else.
func sealAddKey(name string) error {
	if !seal.ValidName(name) || keyring.ValidName(name) != nil {
		return fmt.Errorf("%q is not a name for the safe: lowercase letters, digits, . _ - (at most 64)", name)
	}
	if name == sealKeyName {
		return errors.New("the safe key is this machine's own and never travels")
	}
	rs, err := loadSafeRecipients()
	if err != nil {
		return err
	}
	es, err := loadSafeIndex()
	if err != nil {
		return err
	}
	v, err := keyring.Get(name)
	if err != nil {
		return err
	}
	sealed, err := seal.Seal([]byte(v), name, rs)
	if err != nil {
		return err
	}
	if err := writeSafeFile(safeSealed(name), sealed); err != nil {
		return err
	}
	return saveSafeIndex(upsertEntry(es, safeEntry{Name: name, Kind: entryKey, Added: time.Now().Format("2006-01-02")}))
}

// openKeyEntry opens a sealed keyring key into this machine's keyring.
func openKeyEntry(w io.Writer, e safeEntry, key *ecdh.PrivateKey, force bool) error {
	if e.Name == sealKeyName || keyring.ValidName(e.Name) != nil {
		return errors.New("not a key the safe may put in the keyring, not opened")
	}
	if _, err := keyring.Get(e.Name); err == nil && !force {
		fmt.Fprintf(w, "%-14s already in the keyring, left as it is (--force replaces it)\n", e.Name)
		return nil
	}
	b, err := os.ReadFile(safeSealed(e.Name))
	if err != nil {
		return err
	}
	plain, err := seal.Open(b, e.Name, key)
	if err != nil {
		return err
	}
	where, err := keyring.Set(e.Name, string(plain))
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "%-14s opened into the keyring (%s)\n", e.Name, where)
	return nil
}

// sealOpen opens entries to their paths with key; it never shows what is inside.
func sealOpen(w io.Writer, key *ecdh.PrivateKey, names []string, force bool) error {
	es, err := loadSafeIndex()
	if err != nil {
		return err
	}
	want := map[string]bool{}
	for _, n := range names {
		want[n] = true
	}
	var probs []string
	found := 0
	for _, e := range es {
		if len(want) > 0 && !want[e.Name] {
			continue
		}
		found++
		if e.Relogin != "" {
			fmt.Fprintf(w, "%-14s re-login needed: %s\n", e.Name, e.Relogin)
			continue
		}
		if e.Kind == entryKey {
			if err := openKeyEntry(w, e, key, force); err != nil {
				probs = append(probs, e.Name+": "+err.Error())
			}
			continue
		}
		dst := expandHome(e.Path)
		if insideHarbor(dst) {
			probs = append(probs, e.Name+": its path is in the harbor's folder, not opened")
			continue
		}
		if _, err := os.Stat(dst); err == nil && !force {
			fmt.Fprintf(w, "%-14s already there, left as it is (--force replaces it): %s\n", e.Name, dst)
			continue
		}
		b, err := os.ReadFile(safeSealed(e.Name))
		if err != nil {
			probs = append(probs, e.Name+": "+err.Error())
			continue
		}
		plain, err := seal.Open(b, e.Name, key)
		if err != nil {
			probs = append(probs, e.Name+": "+err.Error())
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			probs = append(probs, e.Name+": "+err.Error())
			continue
		}
		if err := os.WriteFile(dst, plain, 0o600); err != nil {
			probs = append(probs, e.Name+": "+err.Error())
			continue
		}
		fmt.Fprintf(w, "%-14s opened to %s\n", e.Name, dst)
	}
	if len(want) > 0 && found < len(want) {
		probs = append(probs, "not all names are in the safe (maren seal list)")
	}
	if len(probs) > 0 {
		return errors.New(strings.Join(probs, "; "))
	}
	return nil
}

func sealList(w io.Writer) error {
	rs, err := loadSafeRecipients()
	if err != nil {
		return err
	}
	es, err := loadSafeIndex()
	if err != nil {
		return err
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tWHERE IT BELONGS\tADDED")
	for _, e := range es {
		where := e.Path
		if e.Kind == entryKey {
			where = "keyring"
		}
		if e.Relogin != "" {
			where = "re-login needed: " + e.Relogin
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\n", e.Name, where, e.Added)
	}
	_ = tw.Flush()
	if len(es) == 0 {
		fmt.Fprintln(w, "(empty: maren seal add <name> <path>, or maren seal logins)")
	}
	fmt.Fprintln(w, "\nSealed to:")
	mine := ""
	if v, err := keyring.Get(sealKeyName); err == nil {
		if k, err := seal.ParsePrivate(v); err == nil {
			mine = seal.ID(k.PublicKey())
		}
	}
	for _, r := range rs {
		me := ""
		if seal.ID(r.Key) == mine {
			me = "  (this machine)"
		}
		fmt.Fprintf(w, "  %-10s %-14s %s%s\n", r.Kind, r.Name, seal.Fingerprint(r.Key), me)
	}
	return nil
}

// resealAll opens every sealed file with key and seals it again to rs.
func resealAll(key *ecdh.PrivateKey, rs []seal.Recipient) error {
	es, err := loadSafeIndex()
	if err != nil {
		return err
	}
	for _, e := range es {
		if e.Relogin != "" {
			continue
		}
		b, err := os.ReadFile(safeSealed(e.Name))
		if err != nil {
			return err
		}
		plain, err := seal.Open(b, e.Name, key)
		if err != nil {
			return fmt.Errorf("%s: %w", e.Name, err)
		}
		out, err := seal.Seal(plain, e.Name, rs)
		if err != nil {
			return err
		}
		if err := writeSafeFile(safeSealed(e.Name), out); err != nil {
			return err
		}
	}
	return nil
}

// safeBundle is what travels to a friend: only public keys, names and sealed files.
type safeBundle struct {
	Recipients string            `json:"recipients"`
	Index      string            `json:"index"`
	Sealed     map[string][]byte `json:"sealed"`
}

func readSafeBundle() (safeBundle, error) {
	var b safeBundle
	r, err := os.ReadFile(safeRecipients())
	if err != nil {
		return b, err
	}
	ix, _ := os.ReadFile(safeIndex())
	b.Recipients, b.Index, b.Sealed = string(r), string(ix), map[string][]byte{}
	es, err := loadSafeIndex()
	if err != nil {
		return b, err
	}
	for _, e := range es {
		if e.Relogin != "" {
			continue
		}
		s, err := os.ReadFile(safeSealed(e.Name))
		if err != nil {
			return b, err
		}
		b.Sealed[e.Name] = s
	}
	return b, nil
}

// receiveSafe keeps a bundle from a friend, when this machine can open it.
func receiveSafe(b safeBundle) (int, error) {
	rs, err := seal.ReadRecipients([]byte(b.Recipients))
	if err != nil {
		return 0, err
	}
	mk, _, err := machineKey(false)
	if err != nil {
		return 0, err
	}
	in := false
	for _, r := range rs {
		in = in || seal.ID(r.Key) == seal.ID(mk.PublicKey())
	}
	if !in {
		return 0, errors.New("this machine is not among the safe's recipients")
	}
	var f safeIndexFile
	if _, err := toml.Decode(b.Index, &f); err != nil {
		return 0, err
	}
	for name, s := range b.Sealed {
		if !seal.ValidName(name) {
			return 0, fmt.Errorf("bad name %q in the bundle", name)
		}
		if _, err := seal.Open(s, name, mk); err != nil {
			return 0, fmt.Errorf("%s: %w", name, err)
		}
	}
	for name, s := range b.Sealed {
		if err := writeSafeFile(safeSealed(name), s); err != nil {
			return 0, err
		}
	}
	if err := writeSafeFile(safeRecipients(), []byte(b.Recipients)); err != nil {
		return 0, err
	}
	return len(f.Entry), saveSafeIndex(f.Entry)
}

func sealSend(w io.Writer, friend string) error {
	hs, err := hosts.Load()
	if err != nil {
		return err
	}
	h := hs[friend]
	if h == nil {
		return fmt.Errorf("no friend %q (maren host list)", friend)
	}
	mk, _, err := machineKey(false)
	if err != nil {
		return err
	}
	rs, err := loadSafeRecipients()
	if err != nil {
		return err
	}
	var stderr bytes.Buffer
	c, err := h.MarenCmd([]string{"seal", "key"}, false)
	if err != nil {
		return err
	}
	c.Stderr = &stderr
	out, err := c.Output()
	if err != nil {
		return hostProblem(h, stderr.String(), err)
	}
	pub, err := seal.ParsePublic(lastLine(string(out)))
	if err != nil {
		return fmt.Errorf("%s did not give its safe key: %w", friend, err)
	}
	known := false
	for _, r := range rs {
		known = known || seal.ID(r.Key) == seal.ID(pub)
	}
	if !known {
		rs = append(rs, seal.Recipient{Name: friend, Kind: seal.KindFriend, Key: pub,
			By: machineName(), Date: time.Now().Format("2006-01-02")})
		if err := resealAll(mk, rs); err != nil {
			return err
		}
		if err := saveSafeRecipients(rs); err != nil {
			return err
		}
		fmt.Fprintf(w, "%s added to the safe (its key %s; compare with maren seal key there)\n", friend, seal.Fingerprint(pub))
	}
	b, err := readSafeBundle()
	if err != nil {
		return err
	}
	body, _ := json.Marshal(b)
	stderr.Reset()
	c, err = h.MarenCmd([]string{"seal", "receive"}, false)
	if err != nil {
		return err
	}
	c.Stdin, c.Stderr = bytes.NewReader(body), &stderr
	got, err := c.Output()
	if err != nil {
		return hostProblem(h, stderr.String(), err)
	}
	fmt.Fprintf(w, "%s: %s\n", friend, strings.TrimSpace(string(got)))
	fmt.Fprintf(w, "There: maren seal open --all\n")
	return nil
}

// loginSpots are the logins the safe knows: a file that can travel, or how
// to log in again where the login is bound to the machine.
func loginSpots() []struct{ name, path, relogin string } {
	home, _ := os.UserHomeDir()
	return []struct{ name, path, relogin string }{
		{"oar-login", oar.AuthFile(os.Getenv), "maren oar login"},
		{"claude-login", filepath.Join(home, ".claude", ".credentials.json"), "claude, then /login"},
		// gh keeps its token in the system's secret store, bound to this machine.
		{"gh-login", "", "gh auth login"},
	}
}

func sealLogins(w io.Writer) error {
	for _, l := range loginSpots() {
		how := l.relogin
		if l.path != "" {
			if st, err := os.Stat(l.path); err == nil && st.Mode().IsRegular() {
				if err := sealAdd(l.name, l.path, ""); err != nil {
					return fmt.Errorf("%s: %w", l.name, err)
				}
				fmt.Fprintf(w, "%-14s sealed (%s)\n", l.name, homePath(l.path))
				continue
			}
		}
		if err := sealAdd(l.name, "", how); err != nil {
			return err
		}
		fmt.Fprintf(w, "%-14s re-login needed on a new machine: %s\n", l.name, how)
	}
	return nil
}

var sealOpenOpts struct{ all, recovery, force bool }
var sealAddRelogin string
var sealAddKeyFlag bool

var sealCmd = &cobra.Command{
	Use:   "seal",
	Short: "The safe: logins and other secrets, sealed, travelling friend to friend only",
	Long: `The safe keeps secrets (logins first) sealed in ~/.maren/safe: never in the
harbor's folder, never on GitHub. They open with this machine's key (kept in
the system's secret store), another friend's, or your recovery phrase.

  maren seal init               a new safe; shows the recovery phrase once
  maren seal logins             seal the oar's and Claude's logins; gh: re-login
  maren seal add <name> <path>  seal a file (--relogin "<how>": note a login instead)
  maren seal add --key <name>   seal a keyring key; it opens into the friend's keyring
  maren seal list               what it holds and who can open it (never values)
  maren seal send <friend>      add a friend and give it the safe (sealed)
  maren seal open --all         on the friend: put everything in its place

The keyring (this machine's secret store) holds the keys maren uses:
  maren seal set <name>         keep a key (anthropic: the oar's API key); asked hidden
  maren seal keys               the keys' names and where they are kept
  maren seal rm <name>          remove a key
  maren seal run <name> --env VAR -- <cmd> [args]   run a command with the key in VAR (never shown)`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error { return sealList(os.Stdout) },
}

var sealInitCmd = &cobra.Command{
	Use:   "init",
	Short: "A new safe: this machine's key and a recovery phrase, shown once",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if !isTerminal() {
			return errors.New("run maren seal init in your own console: the recovery phrase is shown there once, and never goes to a file or a log")
		}
		return sealInit(os.Stdout)
	},
}

var sealAddCmd = &cobra.Command{
	Use:   "add <name> [path]",
	Short: "Seal a file into the safe (--key: a keyring key; --relogin \"<how>\": a login bound to this machine)",
	Args:  cobra.RangeArgs(1, 2),
	RunE: func(cmd *cobra.Command, args []string) error {
		if sealAddKeyFlag {
			if len(args) != 1 || sealAddRelogin != "" {
				return errors.New("--key takes the key's name only: maren seal add --key <name>")
			}
			if err := sealAddKey(args[0]); err != nil {
				return err
			}
			info("%s (a keyring key) is in the safe", args[0])
			return nil
		}
		if (len(args) == 2) == (sealAddRelogin != "") {
			return errors.New("give a path, or --relogin \"<how to log in again>\"")
		}
		path := ""
		if len(args) == 2 {
			path = args[1]
		}
		if err := sealAdd(args[0], path, sealAddRelogin); err != nil {
			return err
		}
		info("%s is in the safe", args[0])
		return nil
	},
}

var sealLoginsCmd = &cobra.Command{
	Use:   "logins",
	Short: "Seal the logins maren needs (oar, Claude); note re-login for gh",
	Args:  cobra.NoArgs,
	RunE:  func(cmd *cobra.Command, args []string) error { return sealLogins(os.Stdout) },
}

var sealListCmd = &cobra.Command{
	Use:   "list",
	Short: "What the safe holds and who can open it (never values)",
	Args:  cobra.NoArgs,
	RunE:  func(cmd *cobra.Command, args []string) error { return sealList(os.Stdout) },
}

var sealOpenCmd = &cobra.Command{
	Use:   "open [name...]",
	Short: "Open sealed files to where they belong (--all; --recovery asks for the phrase)",
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 && !sealOpenOpts.all {
			return errors.New("name what to open, or --all")
		}
		var key *ecdh.PrivateKey
		if sealOpenOpts.recovery {
			if !term.IsTerminal(int(os.Stdin.Fd())) {
				return errors.New("--recovery asks for the phrase in your own console")
			}
			fmt.Fprint(os.Stderr, "Recovery phrase (not shown): ")
			b, err := term.ReadPassword(int(os.Stdin.Fd()))
			fmt.Fprintln(os.Stderr)
			if err != nil {
				return err
			}
			if key, err = parseRecoveryPhrase(string(b)); err != nil {
				return err
			}
		} else {
			k, _, err := machineKey(false)
			if err != nil {
				return err
			}
			key = k
		}
		return sealOpen(os.Stdout, key, args, sealOpenOpts.force)
	},
}

var sealKeyCmd = &cobra.Command{
	Use:   "key",
	Short: "This machine's public safe key (made when missing); its fingerprint goes to stderr",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		k, made, err := machineKey(true)
		if err != nil {
			return err
		}
		if made {
			info("a safe key for this machine is made, kept in the keyring")
		}
		info("fingerprint %s", seal.Fingerprint(k.PublicKey()))
		fmt.Println(seal.EncodePublic(k.PublicKey()))
		return nil
	},
}

var sealSendCmd = &cobra.Command{
	Use:   "send <friend>",
	Short: "Add a friend to the safe and give it the safe, sealed, over the friend's own channel",
	Args:  cobra.ExactArgs(1),
	RunE:  func(cmd *cobra.Command, args []string) error { return sealSend(os.Stdout, args[0]) },
}

var sealReceiveCmd = &cobra.Command{
	Use:    "receive",
	Short:  "Keep a safe sent by a friend (stdin; used by seal send)",
	Hidden: true,
	Args:   cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		var b safeBundle
		if err := json.NewDecoder(os.Stdin).Decode(&b); err != nil {
			return err
		}
		n, err := receiveSafe(b)
		if err != nil {
			return err
		}
		fmt.Printf("the safe is here (%d things)\n", n)
		return nil
	},
}

func init() {
	sealAddCmd.Flags().BoolVar(&sealAddKeyFlag, "key", false, "seal the keyring key of that name (it opens into the friend's keyring)")
	sealAddCmd.Flags().StringVar(&sealAddRelogin, "relogin", "", "a login that cannot travel: how to log in again")
	sealOpenCmd.Flags().BoolVar(&sealOpenOpts.all, "all", false, "open everything")
	sealOpenCmd.Flags().BoolVar(&sealOpenOpts.recovery, "recovery", false, "open with the recovery phrase (asked, hidden)")
	sealOpenCmd.Flags().BoolVar(&sealOpenOpts.force, "force", false, "replace files already there")
	sealCmd.AddCommand(sealInitCmd, sealAddCmd, sealLoginsCmd, sealListCmd, sealOpenCmd, sealKeyCmd, sealSendCmd, sealReceiveCmd)
	rootCmd.AddCommand(sealCmd)
}

// lastLine is the last non-empty line of s, trimmed (a friend's maren may print notes first).
func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}
