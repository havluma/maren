package cmd

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/havluma/maren/internal/config"
)

// What the new console's input box takes from maren: names for Tab, the
// clipboard, and where the box and its drafts are kept (next to the old
// composer's draft, which becomes a draft the first time).

func deckDraftsFile() string   { return filepath.Join(config.Home(), "deck-drafts.json") }
func deckOldDraftFile() string { return filepath.Join(config.Home(), "compose-draft.json") }

// deckNames are the names Tab completes: the islands (here, and on friends
// as their last report has them), the deckhands running now and the repos. It
// is read when you start typing, not on a timer; it only reads session
// records, it does not look at git or GitHub.
func deckNames() []string {
	var out []string
	if repos, err := config.Repos(); err == nil {
		for _, r := range repos {
			out = append(out, r.Name)
		}
	}
	seen := map[string]bool{}
	for _, n := range out {
		seen[n] = true
	}
	// vessels: the keepers and their children are the folders in vessels/.
	if ents, err := os.ReadDir(config.VesselsDir()); err == nil {
		for _, e := range ents {
			if n := e.Name(); e.IsDir() && !strings.HasPrefix(n, ".") && !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	return out
}

// deckPaste is Ctrl+V: the clipboard's text, or the path of a screenshot or
// copied files on it, as the old console's paste wrote them.
func deckPaste() (string, error) {
	p, err := consolePaste(false)
	if err != nil {
		return "", err
	}
	if p.Text != "" {
		return p.Text, nil
	}
	var parts []string
	for _, f := range p.Files {
		kind := "file"
		switch strings.ToLower(filepath.Ext(f)) {
		case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp":
			kind = "image"
		}
		if p.Image {
			kind = "image"
		}
		parts = append(parts, "["+kind+": "+f+"]")
	}
	return strings.Join(parts, " ") + " ", nil
}
