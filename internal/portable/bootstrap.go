package portable

import (
	"net/url"
	"os/exec"
	"strings"
)

// Step is one step of bringing a fresh machine up to the home.
type Step struct {
	Title    string   `json:"title"`
	Why      string   `json:"why,omitempty"`
	Commands []string `json:"commands"`
	// Done: true when this machine already has it (only known for tools).
	Done bool `json:"done,omitempty"`
}

// Tool is a program a home needs on PATH, and how Windows gets it.
type Tool struct {
	Name, Install string
}

// Tools are what the harbor and islands run.
var Tools = []Tool{
	{"git", "winget install --id Git.Git -e"},
	{"go", "winget install --id GoLang.Go -e"},
	{"gh", "winget install --id GitHub.cli -e"},
	{"node", "winget install --id OpenJS.NodeJS.LTS -e"},
	{"claude", "npm install -g @anthropic-ai/claude-code"},
	{"maren", "irm https://raw.githubusercontent.com/havluma/maren/main/install.ps1 | iex"},
	{"vessel", "go install github.com/havluma/vessel/cmd/vessel@latest"},
}

// LookPath finds a program (tests replace it).
var LookPath = exec.LookPath

// Plan is the bring-up of a fresh Windows machine to the home that r saw:
// tools, logins, the harbor from its remote and friends, the islands'
// worktrees from their pushed branches. It is only a plan: nothing runs.
func Plan(r *Report) []Step {
	var steps []Step
	var missing []string
	for _, t := range Tools {
		if _, err := LookPath(t.Name); err != nil {
			missing = append(missing, t.Install)
		}
	}
	tools := Step{Title: "Install the tools", Why: "git, Go, the GitHub CLI, Node and Claude Code, the program and the vessel",
		Commands: missing, Done: len(missing) == 0}
	if tools.Done {
		tools.Commands = []string{"(all on PATH here)"}
	}
	steps = append(steps, tools)

	steps = append(steps, Step{Title: "Log in again (never copied)",
		Why: "logins and secrets stay on the machine that made them",
		Commands: []string{
			"gh auth login",
			"claude login",
			"maren oar login",
			"maren key set <name>   (each name in 'maren key list' on the old machine)",
		}})

	home := Step{Title: "Settings and friends", Why: "config.toml and hosts.toml do not travel yet: set them again"}
	if r.Remote != "" {
		home.Commands = append(home.Commands, "maren config set harbor_remote "+withoutLogin(r.Remote))
	} else {
		home.Commands = append(home.Commands, "maren config set harbor_remote <the harbor's private repo>")
	}
	for _, f := range r.Friends {
		home.Commands = append(home.Commands, "maren friend add "+f+" ...   (its address; its token is entered again)")
	}
	steps = append(steps, home)

	steps = append(steps, Step{Title: "Wake the harbor here",
		Why:      "it fetches the harbor repo from its remote, then takes the newest harbor (conversation, marks, ledger) from a friend that is awake",
		Commands: []string{"maren harbor", "maren memory sync"}})

	islands := Step{Title: "Rebuild the islands' worktrees from their branches",
		Why: "a worktree is never copied: it is made again from the pushed branch"}
	for _, is := range r.Islands {
		switch {
		case is.Branch == "":
			continue
		case is.Dirty > 0 || is.Unpushed > 0 || is.Err != "":
			islands.Commands = append(islands.Commands, "# "+is.Session+": cannot be rebuilt as it is here (push it first: maren home check)")
		default:
			islands.Commands = append(islands.Commands,
				"git -C <clone of "+repoOf(is.Session)+"> worktree add "+quote(is.Worktree)+" "+is.Branch+"   # "+is.Session)
		}
	}
	if len(islands.Commands) == 0 {
		islands.Commands = []string{"(no open island)"}
	}
	steps = append(steps, islands)

	steps = append(steps, Step{Title: "Check",
		Why:      "the new home says what it still misses",
		Commands: []string{"maren setup", "maren home check"}})
	return steps
}

// withoutLogin drops a user and password from a URL: they never go into a
// plan that is printed.
func withoutLogin(u string) string {
	p, err := url.Parse(u)
	if err != nil || p.User == nil {
		return u
	}
	p.User = nil
	return p.String()
}

func repoOf(session string) string {
	repo, _, _ := strings.Cut(session, "/")
	return repo
}

func quote(p string) string {
	if strings.ContainsAny(p, " \t") {
		return `"` + p + `"`
	}
	return p
}
