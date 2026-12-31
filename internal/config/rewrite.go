package config

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// ErrNotUndone: a failed move could not put everything back.
var ErrNotUndone = errors.New("NOT UNDONE")

// BusyError is returned when something still runs.
type BusyError struct{ What []string }

func (e *BusyError) Error() string {
	return "still running: " + strings.Join(e.What, ", ")
}

// homeLock takes a lock file next to the homes (not inside: an open file
// in a folder stops its rename on Windows). A lock older than ten minutes
// is from a move that died and is taken over.
func homeLock(path string) (func(), error) {
	for attempt := 0; attempt < 2; attempt++ {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			fmt.Fprintf(f, "%d %s\n", os.Getpid(), time.Now().Format(time.RFC3339))
			f.Close()
			return func() { _ = os.Remove(path) }, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
		if fi, err := os.Stat(path); err == nil && time.Since(fi.ModTime()) > 10*time.Minute {
			_ = os.Remove(path)
			continue
		}
		break
	}
	return nil, &BusyError{What: []string{"another move of the home (" + path + ")"}}
}

// skipDirs are not searched for .toml files to rewrite: code (worktrees,
// clones, an island's work), agent transcripts and logins, and folders
// with git history of their own (the harbor, the sea).
var skipDirs = map[string]bool{".git": true, "node_modules": true, "agent": true, "pi": true, "azure": true, "work": true}
var skipTop = map[string]bool{"worktrees": true, "clones": true, "harbor": true, "sea": true, "tide": true}

func rewriteTomls(logf func(string, ...any), root string, pairs [][2]string, oldRepo, newRepo string) {
	changed := 0
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if p == root {
				return nil
			}
			if skipDirs[d.Name()] || (filepath.Dir(p) == root && skipTop[d.Name()]) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.EqualFold(filepath.Ext(p), ".toml") || !d.Type().IsRegular() {
			return nil
		}
		if fi, err := d.Info(); err != nil || fi.Size() > 4<<20 {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			logf("reading %s: %v", p, err)
			return nil
		}
		text := rewriteToml(string(b), pairs)
		if text == string(b) {
			return nil
		}
		if err := writeFileAtomic(p, []byte(text)); err != nil {
			logf("writing %s: %v", p, err)
			return nil
		}
		changed++
		return nil
	})
	logf("rewrote paths in %d settings files", changed)
}

// rewriteToml writes the paths in one .toml file anew.
func rewriteToml(text string, pairs [][2]string) string {
	for _, p := range pairs {
		for _, v := range pathForms(p[0], p[1]) {
			text = replaceBounded(text, v[0], v[1], runtime.GOOS == "windows")
		}
	}
	return text
}

// pathForms are the ways a path is written in a .toml file: as it is, with
// forward slashes, and with backslashes escaped in a "basic string".
func pathForms(from, to string) [][2]string {
	forms := [][2]string{{from, to}}
	if strings.Contains(from, `\`) {
		forms = append(forms,
			[2]string{strings.ReplaceAll(from, `\`, `\\`), strings.ReplaceAll(to, `\`, `\\`)},
			[2]string{filepath.ToSlash(from), filepath.ToSlash(to)})
	}
	return forms
}

// replaceBounded replaces old with new where old is a whole path (prefix):
// what follows is a separator, a quote, white space or the end, so .maren
// is not taken out of .maren-old or .marens.
func replaceBounded(text, old, new string, fold bool) string {
	if old == "" {
		return text
	}
	hay, needle := text, old
	if fold {
		hay, needle = asciiLower(text), asciiLower(old) // same byte positions as text
	}
	var b strings.Builder
	i := 0
	for {
		j := strings.Index(hay[i:], needle)
		if j < 0 {
			b.WriteString(text[i:])
			return b.String()
		}
		j += i
		end := j + len(needle)
		b.WriteString(text[i:j])
		if pathEnd(text, end) {
			b.WriteString(new)
		} else {
			b.WriteString(text[j:end])
		}
		i = end
	}
}

// mapPath gives a path its new place (any of the path forms git or the
// files use), or "" when it is not inside a moved folder.
func mapPath(p string, pairs [][2]string) string {
	for _, pr := range pairs {
		for _, f := range [][2]string{pr, {filepath.ToSlash(pr[0]), filepath.ToSlash(pr[1])}} {
			if hasPathPrefix(p, f[0]) {
				return filepath.FromSlash(f[1] + p[len(f[0]):])
			}
		}
	}
	return ""
}

// repairWorktrees tells git where the worktrees are now. The main checkouts
// come from the repos, sessions and islands; each lists its worktrees, and
// those inside a moved folder are repaired at their new path. A main that
// moved itself (maren repo move) is repaired too: git worktree repair in it
// points every worktree's .git file at its new place.
func repairWorktrees(logf func(string, ...any), home string, pairs [][2]string) {
	git, err := exec.LookPath("git")
	if err != nil {
		logf("git not found: worktrees not repaired (run git worktree repair in each repo)")
		return
	}
	mains := map[string]bool{}
	add := func(p string) {
		if p == "" {
			return
		}
		if q := mapPath(p, pairs); q != "" {
			p = q
		}
		p = filepath.Clean(filepath.FromSlash(p))
		if isDir(p) {
			mains[p] = true
		}
	}
	globs := []string{"repos/*/repo.toml", "vessels/*/session.toml", "islands/*/island.toml"}
	for _, g := range globs {
		files, _ := filepath.Glob(filepath.Join(home, filepath.FromSlash(g)))
		for _, f := range files {
			var v struct {
				Path     string `toml:"path"`
				Kind     string `toml:"kind"`
				RepoRoot string `toml:"repo_root"`
				Root     string `toml:"root"`
				Members  []struct {
					RepoRoot string `toml:"repo_root"`
				} `toml:"members"`
			}
			if _, err := toml.DecodeFile(f, &v); err != nil {
				continue
			}
			if v.Kind != "folder" {
				add(v.Path)
			}
			add(v.RepoRoot)
			add(v.Root)
			for _, mb := range v.Members {
				add(mb.RepoRoot)
			}
		}
	}
	roots := make([]string, 0, len(mains))
	for r := range mains {
		roots = append(roots, r)
	}
	sort.Strings(roots)
	for _, root := range roots {
		if !exists(filepath.Join(root, ".git")) {
			continue
		}
		out, err := runGit(git, root, "worktree", "list", "--porcelain")
		if err != nil {
			logf("%s: git worktree list: %v", root, err)
			continue
		}
		mainMoved := false
		for _, pr := range pairs {
			if hasPathPrefix(root, filepath.Clean(filepath.FromSlash(pr[1]))) {
				mainMoved = true
			}
		}
		var moved []string
		linked := 0
		sc := bufio.NewScanner(strings.NewReader(out))
		for sc.Scan() {
			wt, ok := strings.CutPrefix(strings.TrimSpace(sc.Text()), "worktree ")
			if !ok {
				continue
			}
			if !samePathLoose(wt, root) {
				linked++
			}
			if q := mapPath(wt, pairs); q != "" && isDir(q) && !samePathLoose(q, root) {
				moved = append(moved, q)
			}
		}
		if len(moved) == 0 && (!mainMoved || linked == 0) {
			continue
		}
		if mainMoved && linked > len(moved) {
			// git worktree repair always fixes every worktree of the main it runs in
			if out, err := runGit(git, root, append([]string{"worktree", "repair"}, moved...)...); err != nil {
				logf("%s: git worktree repair: %v %s", root, err, strings.TrimSpace(out))
				continue
			}
			logf("%s: repaired its %d worktrees (the main checkout moved)", root, linked)
			continue
		}
		if out, err := runGit(git, root, append([]string{"worktree", "repair"}, moved...)...); err != nil {
			logf("%s: git worktree repair: %v %s", root, err, strings.TrimSpace(out))
			continue
		}
		logf("%s: repaired %d worktrees", root, len(moved))
	}
}

func runGit(git, dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	c := exec.CommandContext(ctx, git, append([]string{"-C", dir}, args...)...)
	out, err := c.CombinedOutput()
	return string(out), err
}

func writeFileAtomic(p string, b []byte) error {
	mode := fs.FileMode(0o644)
	if fi, err := os.Stat(p); err == nil {
		mode = fi.Mode().Perm()
	}
	tmp := p + ".maren-tmp"
	if err := os.WriteFile(tmp, b, mode); err != nil {
		return err
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }

func isDir(p string) bool { fi, err := os.Stat(p); return err == nil && fi.IsDir() }

func samePathLoose(a, b string) bool {
	a, b = filepath.Clean(filepath.FromSlash(a)), filepath.Clean(filepath.FromSlash(b))
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// asciiLower lowers A-Z only, so every byte stays where it was.
func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// pathEnd says whether a path may end at text[i]: the end, a separator, a
// quote, white space, or punctuation that ends a sentence or a list.
func pathEnd(text string, i int) bool {
	if i >= len(text) {
		return true
	}
	switch c := text[i]; c {
	case '\\', '/', '"', '\'', ' ', '\t', '\r', '\n', ',', ']', ')', ';', ':':
		return true
	case '.':
		return i+1 >= len(text) || text[i+1] == ' ' || text[i+1] == '\n' || text[i+1] == '\r'
	}
	return false
}
