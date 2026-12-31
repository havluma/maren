// Package portable says what of a home would be lost if its machine died
// now, and how a fresh machine is brought up to the same home (docs/one-home.md).
//
// It knows the layout of maren's home (in
// ~/.maren) and the vessel's own home (~/.vessel). It only reads: it never
// changes a file, a repo or a remote, and it never prints a file's content
// (some of them hold secrets or customer data).
package portable

import (
	"os"
	"path/filepath"
)

// Travel is how a kind of state reaches another machine today.
type Travel string

const (
	// Remote: committed in the harbor repo, pushed to its private remote
	// (and given to the friends).
	Remote Travel = "harbor remote"
	// Friends: given to the friends with the harbor when it moves or after
	// a commit (a git bundle and files over their own connection), never to
	// a remote.
	Friends Travel = "friends"
	// Sync: copied to and from friends only when asked (memory sync).
	Sync Travel = "friends, on demand"
	// GitHub: pushed branches; what is not pushed stays here.
	GitHub Travel = "GitHub branches"
	// None: kept only on this machine.
	None Travel = "not at all"
	// Rebuilt: made again on a new machine (caches, clones, builds).
	Rebuilt Travel = "rebuilt"
	// Setup: logins and secrets, entered again on a new machine, never
	// copied.
	Setup Travel = "set up again"
	// Local: true of this machine only (logs, where the harbor is awake).
	Local Travel = "machine-local"
)

// Holds says whether a kind may hold secrets or customer data.
type Holds string

const (
	Nothing  Holds = ""
	Secrets  Holds = "secrets"
	Customer Holds = "customer data"
	Both     Holds = "secrets, customer data"
)

// Kind is one kind of state in the home.
type Kind struct {
	Path   string // relative to the home, slash-separated; a * matches one name
	What   string
	Travel Travel
	Holds  Holds
}

// Layout is every kind of state under ~/.maren that the check looks at, in
// the order of docs/one-home.md. Kinds the check handles itself (the harbor, its
// conversation, marks and ledger, sessions and their worktrees, the sea)
// are listed too, so the list stays the whole picture.
var Layout = []Kind{
	{"harbor", "the harbor repo: SELF, ANCHORS, WORDS, memory, journal, vessel notes, and home/ (the parts below that go to the remote)", Remote, Customer},
	{"vessels/harbor/agent", "the harbor's conversation and its checkpoints", Friends, Both},
	{"harbor/harbor.keep.json", "the harbor's keep marks", Friends, Customer},
	{"harbor/ledger.jsonl", "the ledger: the harbor's answers to islands and what came of them", Friends, Customer},
	{"vessels/*/session.toml", "islands' state in their vessel folders: session.toml, prompt.md, the conversation, runs", None, Both},
	{"worktrees", "island worktrees: their commits and uncommitted changes", GitHub, Customer},
	{"config.toml", "global settings (in the harbor's home/config, secret lines stripped)", Remote, Nothing},
	{"repos/*/repo.toml", "personal settings per repo (in the harbor's home/repos)", Remote, Nothing},
	{"hosts.toml", "friends: their addresses (in the harbor's home/hosts; tokens set up again)", Remote, Secrets},
	{"saga", "the saga: every island that ever was (in the harbor's home/saga)", Remote, Nothing},
	{"vessels", "vessels (crew and repo vessels): purpose, manifest and map (in the harbor's home/crew)", Remote, Nothing},
	{"repos/*/memory.md", "what islands learned, per repo", Sync, Customer},
	{"repos/*/skills", "skills, per repo and for all work (repos/_all)", Sync, Nothing},
	{"repos/*/tools", "live tools, per repo and for all work (repos/_all)", Sync, Nothing},
	{"repos/*/envs", "environments: dotenv files and their own files", Setup, Secrets},
	{"safe", "the safe: secrets sealed to the friends' keys (maren seal send)", Friends, Secrets},
	{"notes.toml", "notes and reminders", None, Customer},
	{"notes-archive.toml", "done and pruned notes", None, Customer},
	{"vessels/*/chore.toml", "deckhands' chores in their vessel folders: their logs, conversations and outputs", None, Customer},
	{"sea", "the sea: ideas, seed, names (its files in the harbor's home/sea)", Remote, Nothing},
	{"listen", "listening: what was heard and its tides", None, Customer},
	{"land", "landing: per-environment state and the ship log", None, Customer},
	{"archive", "removed sessions, kept for a while", None, Both},
	{"attachments", "pasted pictures and files", None, Customer},
	{"friends.json", "how the friends were lately", Local, Nothing},
	{"keyring", "the keyring file (when there is no system store)", Setup, Secrets},
	{"server-token", "this machine's server token", Setup, Secrets},
	{"access.toml", "access rules", None, Nothing},
	{"harbor-where.json", "whether the harbor is awake here", Local, Nothing},
	{"harbor-remote.json", "how the harbor's remote and friends went lately", Local, Nothing},
	{"oar", "the oar's turn and branch logs", Local, Nothing},
	{"clones", "repos cloned for sessions", Rebuilt, Customer},
	{"crew/maren", "warm crew clones", Rebuilt, Customer},
	{"workspaces", "workspace folders", Rebuilt, Nothing},
	{"cache", "caches: pull requests, releases", Rebuilt, Nothing},
	{"tide", "builds of new versions", Rebuilt, Nothing},
	{"weight", "turn weights", Local, Nothing},
	{"usage.json", "model usage", Local, Nothing},
}

// Home is the program's home: $OWEN_HOME, $MAREN_HOME, else ~/.maren (or
// ~/.owen when only that is there), as the program itself finds it.
func Home() (string, error) {
	for _, env := range []string{"OWEN_HOME", "MAREN_HOME"} {
		if h := os.Getenv(env); h != "" {
			return h, nil
		}
	}
	uh, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	h := filepath.Join(uh, ".maren")
	if _, err := os.Stat(h); err != nil {
		if fi, err := os.Stat(filepath.Join(uh, ".owen")); err == nil && fi.IsDir() {
			return filepath.Join(uh, ".owen"), nil
		}
	}
	return h, nil
}

// Paths of the parts the check looks at itself.
const (
	harborDir        = "harbor"
	harborAgentDir   = "vessels/harbor/agent"
	harborMarks      = "harbor/harbor.keep.json"
	harborLedger     = "harbor/ledger.jsonl"
	harborWhereFile  = "harbor-where.json"
	harborRemoteFile = "harbor-remote.json"
	configFile       = "config.toml"
	hostsFile        = "hosts.toml"
	sessionsDir      = "vessels/*/session.toml"
	// stayedFile names the files of the remote kinds that stayed on this
	// machine (too big, not text, or looking like customer data), with why;
	// secretsFile names the secret lines stripped on the way, to be set up
	// again. The program writes both in the harbor repo.
	stayedFile  = "harbor/home/rebuild/stayed.txt"
	secretsFile = "harbor/home/rebuild/secrets.txt"
)

// handled are the kinds the check looks at itself, not by the table.
var handled = map[string]bool{
	"harbor": true, harborAgentDir: true, harborMarks: true,
	harborLedger: true, sessionsDir: true, "worktrees": true, "vessels": true,
}
