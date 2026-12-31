package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

var validName = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9._-]*[A-Za-z0-9])?$`)

// RepoSettings is used both for the personal, machine-local file
// ~/.maren/repos/<name>/repo.toml and for the shared, committed file
// <repo>/.maren/config.toml.
type RepoSettings struct {
	Path            string              `toml:"path"` // personal repo file only
	Kind            string              `toml:"kind"` // "" (git repo) or "folder" (plain directory)
	DefaultTemplate string              `toml:"default_template"`
	Setup           []string            `toml:"setup"`
	Env             map[string]string   `toml:"env"`
	Files           []FileRule          `toml:"files"`
	Templates       map[string]Template `toml:"templates"`
	// Owner is who rules the repo's islands: "harbor" when the harbor
	// decides and lands them (its islands never wait for you in NEEDS YOU;
	// their decisions go to the harbor), "" (or "you") for you.
	Owner string `toml:"owner"`
}

// Owner is who rules the repo's islands: "harbor" or "" (you); the
// personal file before the shared one.
func (r *Repo) Owner() string {
	o := r.Personal.Owner
	if o == "" {
		o = r.Shared.Owner
	}
	if strings.EqualFold(strings.TrimSpace(o), "harbor") {
		return "harbor"
	}
	return ""
}

// HarborRules reports whether the harbor rules the repo (Owner() is
// "harbor").
func (r *Repo) HarborRules() bool {
	return r.Owner() == "harbor"
}

// Repo is a registered git repository.
type Repo struct {
	Name     string
	Root     string // main checkout
	Personal RepoSettings
	Shared   RepoSettings
}

// IsFolder reports whether the repo is a plain directory without git.
func (r *Repo) IsFolder() bool { return r.Personal.Kind == "folder" }

// RepoHome is ~/.maren/repos/<name>; a good place for personal files
// (e.g. test appsettings) referenced via {repo_home}.
func RepoHome(name string) string {
	return filepath.Join(ReposDir(), name)
}

func repoFile(name string) string { return filepath.Join(RepoHome(name), "repo.toml") }

// SharedConfigPath is the committed per-repo config.
func SharedConfigPath(root string) string { return filepath.Join(root, ".maren", "config.toml") }

func loadRepo(name string) (*Repo, error) {
	r := &Repo{Name: name}
	if _, err := toml.DecodeFile(repoFile(name), &r.Personal); err != nil {
		return nil, fmt.Errorf("reading %s: %w", repoFile(name), err)
	}
	r.Root = filepath.FromSlash(r.Personal.Path)
	if _, err := toml.DecodeFile(SharedConfigPath(r.Root), &r.Shared); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("reading %s: %w", SharedConfigPath(r.Root), err)
	}
	return r, nil
}

// Repos returns all registered repositories.
func Repos() ([]*Repo, error) {
	entries, err := os.ReadDir(ReposDir())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []*Repo
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if _, err := os.Stat(repoFile(e.Name())); err != nil {
			continue
		}
		r, err := loadRepo(e.Name())
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// RepoByName loads a registered repo by its alias.
func RepoByName(name string) (*Repo, error) {
	if _, err := os.Stat(repoFile(name)); err != nil {
		return nil, fmt.Errorf("no registered repo %q (see: maren repo list)", name)
	}
	return loadRepo(name)
}

// RepoByRoot finds the registered repo for a main checkout path.
func RepoByRoot(root string) (*Repo, error) {
	repos, err := Repos()
	if err != nil {
		return nil, err
	}
	for _, r := range repos {
		if samePath(r.Root, root) {
			return r, nil
		}
	}
	return nil, nil
}

// NormPath makes a path absolute and resolves symlinks and Windows short
// (8.3) names so paths can be compared.
func NormPath(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	return filepath.Clean(p)
}

func samePath(a, b string) bool {
	a, b = NormPath(a), NormPath(b)
	if os.PathSeparator == '\\' {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// RegisterRepo creates ~/.maren/repos/<name>/repo.toml for root (tests).
func RegisterRepo(name, root string) (*Repo, error) { return register(name, root, "") }

// RegisterFolder registers a plain directory (no git) so sessions can run in it.
func RegisterFolder(name, root string) (*Repo, error) { return register(name, root, "folder") }

func register(name, root, kind string) (*Repo, error) {
	if existing, err := RepoByRoot(root); err != nil || existing != nil {
		return existing, err
	}
	if name == "" {
		name = Slug(filepath.Base(root), 40)
	} else if !validName.MatchString(name) {
		return nil, fmt.Errorf("invalid repo name %q: use letters, digits, '.', '_' or '-', starting and ending with a letter or digit", name)
	}
	if name == "" {
		name = "repo"
	}
	base := name
	for i := 2; ; i++ {
		if _, err := os.Stat(repoFile(name)); errors.Is(err, fs.ErrNotExist) {
			break
		}
		name = fmt.Sprintf("%s-%d", base, i)
	}
	if err := os.MkdirAll(RepoHome(name), 0o755); err != nil {
		return nil, err
	}
	content := fmt.Sprintf(repoTemplate, name, filepath.ToSlash(root))
	if kind != "" {
		content = strings.Replace(content, "\npath = ", "\nkind = '"+kind+"'   # no git: sessions run directly in this folder\npath = ", 1)
	}
	if err := os.WriteFile(repoFile(name), []byte(content), 0o644); err != nil {
		return nil, err
	}
	return loadRepo(name)
}

const repoTemplate = `# Personal (machine-local, never committed) maren settings for repo %q.
# Shared settings for everyone can live in <repo>/.maren/config.toml.
path = '%s'

# default_template = "default"

# Local files to put into every new session worktree. Relative "from" paths
# resolve against the repo's main checkout; {repo_home} is this directory,
# a good place to keep test-environment config that must not be committed.
#
# [[files]]
# from = "{repo_home}/appsettings.Test.json"
# to   = "src/MyApp/appsettings.Development.json"
# mode = "copy"        # or "link"

# Commands run in a new worktree after files are copied.
# setup = ["dotnet restore"]

# Environment variables for the agent.
# [env]
# ASPNETCORE_ENVIRONMENT = "Test"
`

// GlobalTemplate starts the global config file when a setting is first set.
const GlobalTemplate = `# maren global configuration.

# Template used when an island gets no --template.
# default_template = "default"

# Where session worktrees are created: <worktree_root>/<repo>/<session>.
# worktree_root = "~/.maren/worktrees"

# Terminal background for maren's colors: "dark" (default) or "light".
# theme = "dark"

# Editor for editing files (default: $VISUAL, $EDITOR, notepad / nano).
# editor = "code --wait"

# How much of the screen the console takes over a session: "full", "half" or
# a percentage (default 60%). The console's 'height full save' sets it.
# console_height = "60%"

# A centred column for a wide (fullscreen) terminal: the console is drawn
# this many columns wide in the middle, with empty margins ("full": the whole
# width, the default). The console's 'width 120' / 'width full' set it.
# console_width = "120"

# The server washes a landed island away as soon as it is safe: its pull
# request merged, nothing uncommitted or unpushed, no agent or terminal has it
# open. Open follow-ups
# become notes, its history is archived. Friends' islands too, at each friend
# round. false: they wait for a tide or 'maren wash'.
# wash_landed = false

# The harbor's private git remote: its repo (memory, journal, skills; anything
# that looks like a secret stripped) is pushed there after each change and
# fetched when it wakes on a machine. Unset or "none": only between your machines.
# harbor_remote = "https://github.com/you/harbor.git"
# The conversation stays off it (it can hold customer details) and travels
# only between your machines, unless you switch it on:
# harbor_remote_conversation = false

# The harbor's structure (its base instructions, default view and general
# skills): cloned into structure/harbor in maren's home, updated by the tide.
# Unset: no structure is cloned.
# harbor_structure = "https://github.com/you/harbor-structure.git"

# Vessel names the daily trim never removes (the harbor is always kept):
# tide_never_trim = ["webapp", "shop"]

# The harbor hears the sea: a PR merged, checks red or green, an island that
# asks, a deckhand back, a wait met or a friend back wakes it for a short turn
# of its own (within seconds, one turn at a time; it may stay silent). false: it
# only answers when spoken to. In repos it rules (owner = "harbor") a ready,
# green PR that asks nothing is landed by a deckhand (harbor_lands = false: not).
# harbor_listen = false
# harbor_lands = false
# An island that works but has had no activity for idle_news (no wait set) is
# news for the harbor ("idle 3h: <island>"); "0": never.
# idle_news = "3h"

# The harbor on the oar: a turn in which nothing moves for harbor_oar_wait (no
# word from the model, no tool) or that runs longer than harbor_oar_limit is
# stopped, and the console says why ('harbor --log' shows its turns).
# harbor_oar_wait = "2m"
# harbor_oar_limit = "20m"
# The harbor answers what comes while it works in threads beside its turn (your
# messages, news): harbor_branch_max threads at once at most, and
# harbor_branch_burst news threads a minute; open (no limit) by default.
# harbor_branch_max = "open"
# harbor_branch_burst = "open"
# The harbor rests (a fresh start of its conversation: anchors, marks and a
# checkpoint kept) when it asks to, and by itself when its conversation is above
# harbor_rest_above tokens ("none": never) and you said nothing to it for
# harbor_rest_idle, or the machine slept. A rest it asks for works at any size.
# harbor_rest_above = "100k"
# harbor_rest_idle = "2h"
# The same for islands and deckhands on the oar (oar_limit:
# default 2h; 'maren oar --log' shows all turns).
# oar_wait = "2m"
# oar_limit = "2h"

# Shell used for setup/test commands (default: cmd /C on Windows, sh -c elsewhere).
# shell = ["pwsh", "-NoProfile", "-Command"]

# Templates: the default pattern for new sessions.
# [templates.default]
# branch     = "{era}/{name}"   # {era} (branch only): the current name, e.g. maren
# model      = "anthropic:sonnet"
# prompt     = "Goal: {goal}"
`
