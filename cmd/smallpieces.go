package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/havluma/maren/internal/config"
	"github.com/havluma/maren/internal/name"
)

// Small pieces that say, the server, the chore and the vessel manifests still use.

func oneLineText(s string) string { return strings.Join(strings.Fields(s), " ") }

// repoMemory returns the repo's memory for the agent guide (newest kept if long).
func repoMemory(repo string) string {
	b, err := os.ReadFile(filepath.Join(config.RepoHome(repo), "memory.md"))
	if err != nil {
		return ""
	}
	var items []string
	for _, l := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "- ") {
			items = append(items, strings.TrimSpace(l))
		}
	}
	text := strings.Join(items, "\n")
	for len(text) > 4000 && len(items) > 1 {
		items = items[1:]
		text = strings.Join(items, "\n")
	}
	return text
}

// repoSkills lists the repo's own skill folders.
func repoSkills(repo string) []string {
	matches, _ := filepath.Glob(filepath.Join(config.RepoHome(repo), "skills", "*", "SKILL.md"))
	var dirs []string
	for _, m := range matches {
		dirs = append(dirs, filepath.Dir(m))
	}
	sort.Strings(dirs)
	return dirs
}

// toolNames are the names the tool goes by: the current one and the
// program's (each once), for the work-repo rule.
func toolNames() string {
	var out []string
	for _, n := range []string{name.Current(), name.Binary} {
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return strings.Join(out, ", ")
}

// tomlQuote is s as a TOML basic string.
func tomlQuote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\t':
			b.WriteString(`\t`)
		case r < 0x20 || r == 0x7f || r == utf8.RuneError:
			fmt.Fprintf(&b, `\u%04X`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// ownExe is the path of this maren (agents should use it, not one on PATH).
func ownExe() string {
	if p, err := os.Executable(); err == nil {
		return p
	}
	return "maren"
}

// deckhand is a chore running in the background (maren chore).
type deckhand struct {
	Name    string
	Repo    string // "" when it has none
	What    string // the chore
	Step    string // its latest progress line, one short line ("" before its first)
	Started time.Time
	Islands []string // the islands it is about (chore --island), besides those its words name
}

func firstNonEmpty(s ...string) string {
	for _, x := range s {
		if x != "" {
			return x
		}
	}
	return ""
}

// lookingEnv carries what you look at to 'maren harbor' (its state says it).
const lookingEnv = "MAREN_HARBOR_LOOKING"
