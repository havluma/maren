package saga

import (
	"errors"
	"hash/fnv"
	"strings"
	"unicode"
)

// Island names are short place names, the way new land is named when it
// rises from the sea: a word from the region of the island's repo (its
// archipelago, archipelago.go), drawn from what the island is about when
// one fits, joined with a word for a place there. Offline and calm: no
// model is asked.

// themes: words in an island's goal -> name beginnings that fit them.
var themes = []struct {
	words    []string
	prefixes []string
}{
	{[]string{"fix", "bug", "broken", "crash", "error", "repair", "wrong"}, []string{"Mend", "Patch"}},
	{[]string{"test", "check", "verify", "e2e"}, []string{"Proof", "Trial"}},
	{[]string{"doc", "readme", "guide", "write"}, []string{"Quill", "Scroll"}},
	{[]string{"console", "tui", "screen", "ui", "view", "show", "display"}, []string{"Lantern", "Glass"}},
	{[]string{"name", "rename", "word"}, []string{"Rune", "Naming"}},
	{[]string{"map", "saga", "history", "story", "journal", "remember"}, []string{"Chart", "Saga"}},
	{[]string{"tide", "restart", "swap"}, []string{"Tide", "Ebb"}},
	{[]string{"harbor", "harbour"}, []string{"Haven", "Quay"}},
	{[]string{"whale"}, []string{"Whale"}},
	{[]string{"ferry", "move", "migrat", "send", "transfer"}, []string{"Ferry", "Crossing"}},
	{[]string{"login", "auth", "access", "secur", "secret", "password", "token"}, []string{"Gate", "Keystone"}},
	{[]string{"fast", "speed", "perf", "slow", "cpu"}, []string{"Swift", "Gale"}},
	{[]string{"memory", "learn", "skill"}, []string{"Mimir", "Lore"}},
	{[]string{"pay", "price", "invoice", "money", "billing", "cost"}, []string{"Gold", "Coin"}},
	{[]string{"mail", "notif", "message", "sms", "bell"}, []string{"Bell", "Herald"}},
	{[]string{"deploy", "release", "build", "ci", "install"}, []string{"Forge", "Anvil"}},
	{[]string{"data", "database", "db", "sql", "migration"}, []string{"Deep", "Well"}},
	{[]string{"api", "endpoint", "server", "backend"}, []string{"Bridge", "Pier"}},
	{[]string{"search", "find", "filter", "radar"}, []string{"Beacon", "Lookout"}},
	{[]string{"island", "sea", "land"}, []string{"Isle", "Shoal"}},
	{[]string{"kiosk", "signup", "booking", "member"}, []string{"Market", "Moot"}},
	{[]string{"plan", "design", "idea"}, []string{"Dream", "Compass"}},
	{[]string{"clean", "tidy", "remove", "delete"}, []string{"Sweep", "Scour"}},
}

var prefixes = []string{
	"Salt", "Drift", "Gull", "Tern", "Kelp", "Wind", "Ember", "Moss", "Stone", "Ash",
	"Fern", "Heather", "Amber", "Birch", "Cloud", "Dusk", "Dawn", "Frost", "Haze", "Iron",
	"Juniper", "Lark", "Mist", "North", "Otter", "Pine", "Rain", "Raven", "Seal", "Shell",
	"Silver", "Storm", "Swan", "Thorn", "Willow", "Wren", "Elder", "Brine", "Coral", "Pearl",
	"Hollow", "Copper", "Foam", "Sorrel", "Rowan", "Linden", "Puffin", "Selkie",
}

var suffixes = []string{
	"holm", "ness", "vik", "mere", "sund", "by", "ey", "skerry",
	"haven", "strand", "fell", "wick", "cove", "shore", "reach", "stack",
}

// Candidates returns names for an island about the given text, best first:
// beginnings drawn from the text, then the others, each with every ending.
// The order is the same for the same text.
func Candidates(about string) []string {
	seed := seedOf(about)
	first := themed(about)
	seen := map[string]bool{}
	for _, p := range first {
		seen[p] = true
	}
	rest := make([]string, 0, len(prefixes))
	for i := range prefixes { // 7 and len(prefixes) share no factor: every one comes once
		p := prefixes[(seed+i*7)%len(prefixes)]
		if !seen[p] {
			seen[p] = true
			rest = append(rest, p)
		}
	}
	var out []string
	for i, p := range append(first, rest...) {
		for j := range suffixes {
			out = append(out, join(p, suffixes[(seed+i*3+j)%len(suffixes)]))
		}
	}
	return out
}

func seedOf(about string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(strings.ToLower(about)))
	return int(h.Sum32() & 0x7fffffff)
}

// themed returns the name beginnings the words of the text speak of, in
// the order they come.
func themed(about string) []string {
	var first []string
	seen := map[string]bool{}
	for _, w := range words(about) {
		for _, t := range themes {
			for _, k := range t.words {
				if matches(w, k) {
					for _, p := range t.prefixes {
						if !seen[p] {
							seen[p] = true
							first = append(first, p)
						}
					}
				}
			}
		}
	}
	return first
}

// matches: a long key matches words that begin with it (secur: security),
// a short one only itself and its plain endings (sea: seas, not search).
func matches(w, k string) bool {
	if len(k) > 3 {
		return strings.HasPrefix(w, k)
	}
	for _, end := range []string{"", "s", "es", "ed", "ing", "er"} {
		if w == k+end {
			return true
		}
	}
	return false
}

func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// join puts a beginning and an ending together without three equal letters
// in a row (Moss + sund -> Mossund) or a doubled e (Rune + ey -> Runey).
func join(p, s string) string {
	ps := []rune(strings.ToLower(p))
	ss := []rune(s)
	if n := len(ps); n >= 2 && len(ss) > 0 && ps[n-1] == ss[0] && ps[n-2] == ss[0] {
		ss = ss[1:]
	} else if n >= 1 && len(ss) > 0 && ps[n-1] == 'e' && ss[0] == 'e' {
		ss = ss[1:]
	}
	return p + string(ss)
}

// Key is how names are compared: case and punctuation do not count.
func Key(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ValidName checks a name given by hand.
func ValidName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("an island needs a name")
	}
	if len([]rune(name)) > 40 {
		return errors.New("an island's name is short: 40 letters at most")
	}
	letter := false
	for _, r := range name {
		switch {
		case unicode.IsLetter(r):
			letter = true
		case unicode.IsDigit(r), r == ' ', r == '-', r == '\'':
		default:
			return errors.New("an island's name has letters, digits, spaces, '-' and ' only")
		}
	}
	if !letter {
		return errors.New("an island's name has at least one letter")
	}
	return nil
}
