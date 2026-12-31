//go:build !windows

package proc

import (
	"os"
	"path/filepath"
	"strings"
)

// rcFiles are the shell start files that may set PATH.
var rcFiles = []string{".profile", ".bash_profile", ".bash_login", ".bashrc", ".zshenv", ".zprofile", ".zshrc"}

// fixUserPath edits the shell start files in the home: lines about PATH
// that name the old folder name the new one instead; when no file puts the
// new folder on PATH (and it is not on it now), ~/.profile gets a line.
func fixUserPath(out, in string) (string, func() error, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", nil, err
	}
	forms := func(p string) []string {
		f := []string{p}
		if rel, err := filepath.Rel(home, p); err == nil && !strings.HasPrefix(rel, "..") && rel != "." {
			f = append(f, "$HOME/"+rel, "${HOME}/"+rel, "~/"+rel)
		}
		return f
	}
	saved := map[string][]byte{}
	undo := func() error {
		var first error
		for p, b := range saved {
			if b == nil {
				if err := os.Remove(p); err != nil && first == nil {
					first = err
				}
			} else if err := os.WriteFile(p, b, 0o644); err != nil && first == nil {
				first = err
			}
		}
		return first
	}
	var said []string
	mentioned := false
	for _, n := range rcFiles {
		p := filepath.Join(home, n)
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		lines := strings.Split(string(b), "\n")
		changed := false
		for i, l := range lines {
			if !strings.Contains(l, "PATH") {
				continue
			}
			if out != "" {
				for _, f := range forms(out) {
					if nl := replacePathWord(l, f, in); nl != l {
						l, changed = nl, true
					}
				}
				lines[i] = l
			}
			for _, f := range forms(in) {
				if strings.Contains(l, f) {
					mentioned = true
				}
			}
		}
		if changed {
			saved[p] = b
			if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
				_ = undo()
				return "", nil, err
			}
			said = append(said, "~/"+n+": "+out+" -> "+in)
		}
	}
	onPath := false
	for _, e := range filepath.SplitList(os.Getenv("PATH")) {
		if samePathEntry(e, in) {
			onPath = true
		}
	}
	if !mentioned && !onPath {
		p := filepath.Join(home, ".profile")
		b, err := os.ReadFile(p)
		if err != nil {
			b = nil
		}
		if _, ok := saved[p]; !ok {
			saved[p] = b
		}
		line := "export PATH=\"" + in + ":$PATH\"   # maren\n"
		if rel, err := filepath.Rel(home, in); err == nil && !strings.HasPrefix(rel, "..") {
			line = "export PATH=\"$HOME/" + rel + ":$PATH\"   # maren\n"
		}
		text := string(b)
		if text != "" && !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		if err := os.WriteFile(p, []byte(text+line), 0o644); err != nil {
			_ = undo()
			return "", nil, err
		}
		said = append(said, "~/.profile puts "+in+" on PATH")
	}
	return strings.Join(said, ", "), undo, nil
}

// replacePathWord replaces old with new in l where old is a whole path
// (what follows is not part of a longer name).
func replacePathWord(l, old, new string) string {
	var b strings.Builder
	for {
		i := strings.Index(l, old)
		if i < 0 {
			b.WriteString(l)
			return b.String()
		}
		end := i + len(old)
		b.WriteString(l[:i])
		if end == len(l) || strings.ContainsRune(":\"' \t;", rune(l[end])) {
			b.WriteString(new)
		} else {
			b.WriteString(old)
		}
		l = l[end:]
	}
}
