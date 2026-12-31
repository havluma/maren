package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/havluma/maren/internal/config"
	"github.com/havluma/maren/internal/keyring"
)

// The vessel (#131): what the harbor keeps of its own and shares with
// every island and deckhand, and the lines its deckhands' tools hold.

// selfFile is the harbor's own part of its instructions: written and kept
// by the harbor alone; maren reads it into the harbor's guide under a
// heading of its own and never rewrites it.
func selfFile() string { return filepath.Join(harborDir(), "SELF.md") }

// wordsFile is the shared dictionary: inner words and signs and what they
// mean, given to every island and deckhand as a legend.
func wordsFile() string { return filepath.Join(harborDir(), "WORDS.md") }

// The size limits: SELF.md in the harbor's guide, WORDS.md as the legend
// of an island or a deckhand (short: a legend, not a book).
const (
	selfLimit  = 8 << 10
	wordsLimit = 3 << 10
)

// clipBytes keeps the start of s within n bytes, never splitting a
// character (every sign carried whole), and says if it cut.
func clipBytes(s string, n int) (string, bool) {
	if len(s) <= n {
		return s, false
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n], true
}

// harborSelf is the SELF.md section of the harbor's guide ("" when there
// is none), and a warning when it is over its limit (only its start is in
// the guide then).
func harborSelf() (section, warning string) {
	b, err := os.ReadFile(selfFile())
	if err != nil || strings.TrimSpace(string(b)) == "" {
		return "", ""
	}
	text, cut := clipBytes(string(b), selfLimit)
	section = "\n## My own part (SELF.md: written and kept by me, the harbor, alone; maren only reads it in)\n" +
		strings.TrimSpace(text) + "\n"
	if cut {
		warning = fmt.Sprintf("SELF.md is %d KB, over its limit of %d KB: only its first %d KB are in your instructions; shorten it (%s)",
			(len(b)+1023)>>10, selfLimit>>10, selfLimit>>10, selfFile())
		section += "[… SELF.md goes on past its limit; the rest is not read]\n"
	}
	return section, warning
}

// selfWarning is the SELF.md warning for the harbor's state ("" when none).
// anchorsFile is the harbor's anchors: lines every compaction of its
// conversation keeps word for word (the harbor writes it).
func anchorsFile() string { return filepath.Join(harborDir(), "ANCHORS.md") }

// wordsLegend is the shared dictionary as a short legend for an island's
// or deckhand's guide ("" when there is none).
func wordsLegend() string {
	b, err := os.ReadFile(wordsFile())
	if err != nil || strings.TrimSpace(string(b)) == "" {
		return ""
	}
	text, cut := clipBytes(strings.TrimSpace(string(b)), wordsLimit)
	out := "\n## Shared words (the legend, from the harbor's WORDS.md)\n" +
		"Words and signs we use among us (islands, deckhands, the harbor); use them inside, speak plainly at the edge (the user, a work repo). " +
		"Only the harbor writes WORDS.md: when a word we need is missing, suggest it in your report (a deckhand: a line `WORD: <word>: <meaning>`; an island: a follow-up `- Word: <word>: <meaning>`) and the harbor adds it.\n" +
		strings.TrimSpace(text) + "\n"
	if cut {
		out += "[… more in " + wordsFile() + "]\n"
	}
	return out
}

// vesselHomes are the folders a deckhand's tools never change by hand:
// maren's home.
func vesselHomes() []string {
	return []string{config.Home()}
}

func sameDir(a, b string) bool {
	return filepath.Clean(a) == filepath.Clean(b)
}

// wordLine is a word a deckhand suggests for the shared words, in its
// answer: "WORD: 間 ma: the pause between". Only the harbor writes
// WORDS.md; it decides and adds them.
var wordLine = regexp.MustCompile(`(?m)^[\s*_>#-]*WORD:\s*(.+)$`)

// suggestedWords are the words an answer suggests (at most 5, each one
// short line).
func suggestedWords(answer string) []string {
	var out []string
	for _, m := range wordLine.FindAllStringSubmatch(answer, 5) {
		if w := truncate(strings.Trim(strings.TrimSpace(m[1]), "*_ "), 200); w != "" {
			out = append(out, w)
		}
	}
	return out
}

// vesselSecrets are maren's own secrets files (besides the ones the oar
// knows by name: .env, keys, auth.json, ...).
func vesselSecrets() []string { return []string{keyring.Dir()} }
