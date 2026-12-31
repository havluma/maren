// Package name is the one place maren's name comes from.
//
// Its name may change again: it dives into the sea and comes up under a
// new one. Each name is an era in the sea's story, kept in
// ~/.maren/sea/names.md, which is only ever added to. The current name is
// the last era there, unless config.toml says name = "...". What changes is
// what the user reads; the config keys, the home, the repo and the program
// stay as they are (Binary).
package name

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/havluma/maren/internal/config"
)

// Binary is the name of the program itself, and the word the texts are
// written with (Say gives them the current name). It does not change with
// an era.
const Binary = "maren"

// Era is one name in the sea's story.
type Era struct {
	Name string
	When string // a date (2006-01-02), a year, or "meant"
	Why  string
}

// first is the story before anyone wrote it down.
var first = []Era{
	{Name: "oven", When: "meant", Why: "what it was meant to be called, before a letter slipped"},
	{Name: "owen", When: "2026", Why: "oven spelled wrong; the slip stayed and became a name"},
	{Name: "maren", When: "2026-10-31", Why: "from mare, the sea"},
}

const header = "# Names\n\nThe sea's story, told in names. Each name is an era; a new one is added at the end,\n" +
	"none is ever rewritten.\n\n"

// Path is the story's file: ~/.maren/sea/names.md.
func Path() string { return filepath.Join(config.Home(), "sea", "names.md") }

// seenPath remembers the last name the console announced.
func seenPath() string { return filepath.Join(config.Home(), "name-seen") }

var eraLine = regexp.MustCompile(`^- (\S+) \(([^)]*)\):?\s*(.*)$`)

// Story is every era, oldest first. Without a names.md it is the story
// before anyone wrote it down: oven (meant) → owen (2026) → maren (2026-10-31).
func Story() []Era {
	f, err := os.Open(Path())
	if err != nil {
		return append([]Era(nil), first...)
	}
	defer f.Close()
	var out []Era
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if m := eraLine.FindStringSubmatch(strings.TrimSpace(sc.Text())); m != nil {
			out = append(out, Era{Name: m[1], When: m[2], Why: m[3]})
		}
	}
	if len(out) == 0 {
		return append([]Era(nil), first...)
	}
	return out
}

var cache struct {
	sync.Mutex
	home, name string
	at         time.Time
}

// Current is the name now: name = "..." in config.toml, else the last era
// of the story, else maren. It is read often (titles, prompts), so it is
// remembered for a moment.
func Current() string {
	home := config.Home()
	cache.Lock()
	defer cache.Unlock()
	if cache.home == home && cache.name != "" && time.Since(cache.at) < 2*time.Second {
		return cache.name
	}
	n := ""
	if g, err := config.LoadGlobal(); err == nil && g != nil {
		n = clean(g.Name)
	}
	if n == "" {
		if s := Story(); len(s) > 0 {
			n = clean(s[len(s)-1].Name)
		}
	}
	if n == "" {
		n = Binary
	}
	cache.home, cache.name, cache.at = home, n, time.Now()
	return n
}

// BranchPrefix is the era's name as the first part of a session branch
// ({era} in a branch pattern, default {era}/{name}): the current name when
// it is one short word, else the binary's name.
func BranchPrefix() string {
	if n := Current(); Valid(n) == nil {
		return n
	}
	return Binary
}

// EarlierBranchPrefixes are the names of earlier eras that can lead a
// branch, newest first: branches made before
// a dive are still recognised.
func EarlierBranchPrefixes() []string {
	cur := BranchPrefix()
	seen := map[string]bool{cur: true}
	var out []string
	story := Story()
	for i := len(story) - 1; i >= 0; i-- {
		if n := story[i].Name; !seen[n] && Valid(n) == nil && story[i].When != "meant" {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}

// clean keeps a name fit for a terminal title and a prompt: no control
// characters (no escape sequences), one line, at most 32 characters.
func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > 32 {
		s = string([]rune(s)[:32])
	}
	return s
}

// Forget drops the remembered name (after a dive, or in tests).
func Forget() {
	cache.Lock()
	cache.name = ""
	cache.Unlock()
}

// Title is the name with a capital first letter, for the start of a sentence.
func Title() string { return capital(Current()) }

func capital(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if n == 0 {
		return s
	}
	return string(unicode.ToUpper(r)) + s[n:]
}

var validName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

// Valid says why a name cannot be an era's name ("" if it can): one short
// word in lower case, so it can also be typed as a command.
func Valid(n string) error {
	if !validName.MatchString(n) {
		return errors.New("a name is one short word: lower-case letters, digits and -, starting with a letter")
	}
	return nil
}

// Dive starts a new era: it appends the name to the story (writing the
// story so far first if it was never written) and never rewrites what is
// there. It returns the name it dove as.
func Dive(newName, why string, now time.Time) (string, error) {
	newName = strings.TrimSpace(newName)
	if err := Valid(newName); err != nil {
		return "", err
	}
	story := Story()
	prev := story[len(story)-1].Name
	if newName == prev {
		return "", fmt.Errorf("the sea's story is already in the era of %s", newName)
	}
	if err := os.MkdirAll(filepath.Dir(Path()), 0o755); err != nil {
		return "", err
	}
	f, err := os.OpenFile(Path(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return "", err
	}
	defer f.Close()
	var b strings.Builder
	old, _ := os.ReadFile(Path())
	switch {
	case len(old) == 0:
		b.WriteString(header)
	case old[len(old)-1] != '\n':
		b.WriteString("\n") // a hand-written last line without its end
	}
	if !written(old) { // the story so far was never written down: it comes first
		for _, e := range first {
			b.WriteString(line(e))
		}
	}
	// If the console never announced a name, it last knew the one before.
	if _, err := os.Stat(seenPath()); errors.Is(err, os.ErrNotExist) {
		_ = os.WriteFile(seenPath(), []byte(prev+"\n"), 0o644)
	}
	why = strings.Join(strings.Fields(why), " ")
	if why == "" {
		why = "it dove, and came up as something new"
	}
	b.WriteString(line(Era{Name: newName, When: now.Format("2006-01-02"), Why: why}))
	if _, err := f.WriteString(b.String()); err != nil { // one write: never half a story
		return "", err
	}
	Forget()
	return prev, nil
}

// written says whether names.md holds at least one era.
func written(b []byte) bool {
	for _, l := range strings.Split(string(b), "\n") {
		if eraLine.MatchString(strings.TrimSpace(l)) {
			return true
		}
	}
	return false
}

func line(e Era) string { return fmt.Sprintf("- %s (%s): %s\n", e.Name, e.When, e.Why) }

// Ceremony is what is said once when a new name comes up ("" if nothing is
// new): "🌊 dove as maren, came up as <new>". The first time it is asked, it
// only remembers the name.
func Ceremony() string {
	cur := Current()
	b, err := os.ReadFile(seenPath())
	seen := strings.TrimSpace(string(b))
	if err != nil || seen == "" {
		_ = os.WriteFile(seenPath(), []byte(cur+"\n"), 0o644)
		return ""
	}
	if seen == cur {
		return ""
	}
	_ = os.WriteFile(seenPath(), []byte(cur+"\n"), 0o644)
	msg := "🌊 dove as " + seen + ", came up as " + cur
	if s := Story(); s[len(s)-1].Name == cur && s[len(s)-1].Why != "" {
		msg += ": " + s[len(s)-1].Why
	}
	return msg
}

// Lately is a line for the presences (the whale, the girl in the red
// dress) when the name changed in the last two weeks ("" otherwise), so
// they may mention it.
func Lately(now time.Time) string {
	s := Story()
	if len(s) < 2 {
		return ""
	}
	last := s[len(s)-1]
	t, err := time.Parse("2006-01-02", last.When)
	if err != nil || now.Sub(t) > 14*24*time.Hour || last.Name != Current() {
		return ""
	}
	return fmt.Sprintf("Lately the tool dove into the sea as %s and came up under a new name, %s (%s): %s. "+
		"You may mention it once, lightly, if it fits.", s[len(s)-2].Name, last.Name, last.When, last.Why)
}

// Say gives a fixed text (help, a welcome) the current name: every word
// "maren" or "Maren" becomes the name, but not where maren is a path, a file
// or a ref (~/.maren, maren.exe, maren-guide.md, havluma/maren, maren/issue-19)
// and never MAREN_ variables. With the name maren, nothing changes.
func Say(text string) string { return sayAs(text, Current()) }

// SayFormat is Say for a printf format: only the fixed text is said in the
// current name (the values filled in later, such as a repo called maren,
// stay as they are), and a % in the name cannot become a verb.
func SayFormat(format string) string {
	return sayAs(format, strings.ReplaceAll(Current(), "%", "%%"))
}

func sayAs(text, n string) string {
	if n == Binary || !strings.Contains(strings.ToLower(text), Binary) {
		return text
	}
	var b strings.Builder
	i := 0
	for {
		j := indexWord(text, i)
		if j < 0 {
			b.WriteString(text[i:])
			return b.String()
		}
		b.WriteString(text[i:j])
		w := text[j : j+len(Binary)]
		if replaceable(text, j, j+len(Binary)) {
			if w[0] == 'M' {
				b.WriteString(capital(n))
			} else {
				b.WriteString(n)
			}
		} else {
			b.WriteString(w)
		}
		i = j + len(Binary)
	}
}

// indexWord finds the next "maren" or "Maren" from i.
func indexWord(s string, i int) int {
	a := strings.Index(s[i:], "maren")
	c := strings.Index(s[i:], "Maren")
	switch {
	case a < 0 && c < 0:
		return -1
	case a < 0:
		return i + c
	case c < 0 || a < c:
		return i + a
	}
	return i + c
}

func replaceable(s string, from, to int) bool {
	if from > 0 && to < len(s) && s[from-1] == '"' && s[to] == '"' {
		return false // "maren" in quotes is a value (the "maren" repo), not the name
	}
	if from > 0 {
		r, _ := utf8.DecodeLastRuneInString(s[:from])
		if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("_./\\-~$%{", r) {
			return false
		}
	}
	if to < len(s) {
		r, _ := utf8.DecodeRuneInString(s[to:])
		if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("_/\\-}", r) {
			return false
		}
		if r == '.' && to+1 < len(s) { // maren.exe, maren.local: a file; "maren." ends a sentence
			if n, _ := utf8.DecodeRuneInString(s[to+1:]); unicode.IsLetter(n) || unicode.IsDigit(n) {
				return false
			}
		}
	}
	return true
}

// Article puts "a" or "an" before n: "an otter session", "a maren session".
func Article(n string) string {
	if n != "" && strings.ContainsRune("aeiouAEIOU", rune(n[0])) {
		return "an " + n
	}
	return "a " + n
}
