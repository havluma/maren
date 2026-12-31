// Package ledger is what is left of the harbor's ledger (#186), the file
// ledger.jsonl in the harbor's home: answers to island questions, from the
// time maren ran islands. Nothing writes it now; it still travels between
// the user's machines with the harbor, merged line by line (the file was only
// ever appended to, so two copies merged stay true).
package ledger

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/havluma/maren/internal/filelock"
)

// File is the ledger's name in the harbor's home.
const File = "ledger.jsonl"

// Path is the ledger in the harbor's folder dir.
func Path(dir string) string { return filepath.Join(dir, File) }

// lock holds the ledger for one change (another maren may write it too).
func lock(path string) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	return filelock.Lock(path+".lock", "the harbor's ledger is busy; try again")
}

// appendLines adds ls (JSON lines) to the file (the caller holds the lock).
func appendLines(path string, ls ...string) error {
	var b strings.Builder
	for _, l := range ls {
		b.WriteString(l)
		b.WriteByte('\n')
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(b.String()); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// Merge adds the lines of the ledger at from (another machine's copy) that
// this one lacks; it returns how many. The ledger travels between the
// user's machines this way, never through git (#186: its texts may hold
// customer details).
func Merge(path, from string) (int, error) {
	theirs, err := os.ReadFile(from)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	unlock, err := lock(path)
	if err != nil {
		return 0, err
	}
	defer unlock()
	ours, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return 0, err
	}
	have := map[string]bool{}
	for _, l := range strings.Split(string(ours), "\n") {
		have[strings.TrimSpace(l)] = true
	}
	var add []string
	for _, l := range strings.Split(string(theirs), "\n") {
		l = strings.TrimSpace(l)
		if l == "" || have[l] || !json.Valid([]byte(l)) {
			continue
		}
		have[l] = true
		add = append(add, l)
	}
	if len(add) == 0 {
		return 0, nil
	}
	return len(add), appendLines(path, add...)
}
