package hosts

// Ready is whether a friend can carry an island of a repo: the tools the
// repo's checks need, maren, the GitHub login and the repo
// itself (cloned there or cloneable). One round trip asks for all of it.
// Whether the friend is well (there, disk, load, current maren) is its
// Health (care.go); PlaceProblem says it for placing islands.

import (
	"fmt"
	pathpkg "path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Placing an island asks more of a friend than other heavy work: room for
// a worktree with its builds, and CPUs to spare.
const (
	PlaceDisk int64   = 5 << 30 // 5 GiB free in the home
	PlaceLoad float64 = 0.8     // 1-minute load per CPU
)

// PlaceProblem says why no island should be placed on a friend that is
// like f ("" when it is well enough): it answers, has room and time, and
// runs the maren it should (want is ours).
func (f Health) PlaceProblem(want string) string {
	if why := f.Burdened(); why != "" {
		return why
	}
	cpus := max(f.CPUs, 1)
	switch {
	case f.Version == "":
		return "maren is not installed there"
	case f.Old:
		return "it runs an older maren (" + f.Version + ", here " + want + ")"
	case f.DiskFree > 0 && f.DiskFree < PlaceDisk:
		return "it has little room for an island (" + GB(f.DiskFree) + " free, wants " + GB(PlaceDisk) + ")"
	case f.Load/float64(cpus) > PlaceLoad:
		return fmt.Sprintf("it is working already (load %.1f on %d CPUs)", f.Load, cpus)
	}
	return ""
}

// Spare is how much a friend has to give: idle CPUs, then disk.
func (f Health) Spare() float64 {
	cpus := float64(max(f.CPUs, 1))
	return (cpus-f.Load)*1000 + float64(f.DiskFree>>30)/1000
}

// toolOf maps the first word of a command to the tool it needs on PATH.
var toolOf = map[string][]string{
	"dotnet": {"dotnet"},
	"npm":    {"node"}, "npx": {"node"}, "node": {"node"}, "playwright": {"node"},
	"pnpm": {"node", "pnpm"}, "yarn": {"node", "yarn"}, "bun": {"bun"}, "deno": {"deno"},
	"go":     {"go"},
	"python": {"python3"}, "python3": {"python3"}, "pip": {"python3"}, "pip3": {"python3"}, "pytest": {"python3"},
	"uv": {"uv"}, "poetry": {"poetry"},
	"cargo": {"cargo"}, "rustc": {"cargo"},
	"make": {"make"}, "mvn": {"mvn"}, "gradle": {"java"}, "gradlew": {"java"}, "java": {"java"},
	"docker": {"docker"}, "pwsh": {"pwsh"},
}

var cmdSplit = regexp.MustCompile(`&&|\|\||[;|\n]`)

// ToolsFor lists the tools a set of command lines needs (sorted), as far
// as maren knows them by name; other commands (cd, echo, a script of the
// repo) need nothing it can check.
func ToolsFor(lines []string) []string {
	seen := map[string]bool{}
	for _, line := range lines {
		for _, part := range cmdSplit.Split(line, -1) {
			for _, w := range strings.Fields(part) {
				if strings.Contains(w, "=") && !strings.HasPrefix(w, "-") {
					continue // VAR=value before the command
				}
				w = strings.ToLower(pathpkg.Base(strings.ReplaceAll(strings.Trim(w, `"'`), `\`, "/")))
				for _, ext := range []string{".exe", ".cmd", ".bat", ".sh"} {
					w = strings.TrimSuffix(w, ext)
				}
				for _, t := range toolOf[w] {
					seen[t] = true
				}
				break
			}
		}
	}
	out := make([]string, 0, len(seen))
	for t := range seen {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

// ToolHint says how to get a tool on a Linux friend.
func ToolHint(t string) string {
	switch t {
	case "git":
		return "sudo apt install git"
	case "gh":
		return "https://cli.github.com"
	case "node", "pnpm", "yarn":
		return "https://nodejs.org (or nvm), then corepack enable for pnpm/yarn"
	case "dotnet":
		return "https://dot.net (e.g. sudo apt install dotnet-sdk-8.0)"
	case "go":
		return "https://go.dev/dl"
	case "python3":
		return "sudo apt install python3 python3-pip"
	case "cargo":
		return "https://rustup.rs"
	}
	return "install " + t + " there"
}

// BaseTools are what every island needs on a friend, besides its agent.
var BaseTools = []string{"git", "gh"}

// Base is what every island needs on a friend whose agent is agent (maren
// itself, which runs the oar).
func Base(agent string) []string { return []string{"git", agent, "gh"} }

// ReadyScriptFor asks a friend in one go (POSIX sh) for the tools (Base
// of agent, then tools), the GitHub login, and whether it can reach the
// repo at url (ghRepo: owner/name on GitHub, or "").
func ReadyScriptFor(agent string, tools []string, url, ghRepo string) string {
	var b strings.Builder
	all := append(Base(agent), tools...)
	b.WriteString("for t in " + strings.Join(all, " ") + `; do echo "tool.$t=$(command -v $t 2>/dev/null)"; done
if gh auth status >/dev/null 2>&1; then echo "gh.login=ok"; fi
T=; command -v timeout >/dev/null 2>&1 && T="timeout 30"
`)
	if url != "" {
		b.WriteString(`if GIT_TERMINAL_PROMPT=0 GIT_SSH_COMMAND="ssh -o BatchMode=yes" $T git ls-remote -q ` + Quote(url) + ` HEAD >/dev/null 2>&1; then echo "repo=ok"`)
		if ghRepo != "" {
			b.WriteString(`; elif $T gh repo view ` + Quote(ghRepo) + ` --json name >/dev/null 2>&1; then echo "repo=ok"`)
		}
		b.WriteString("; fi\n")
	}
	b.WriteString(`echo "ready=ok"`)
	return b.String()
}

// Answer is what ReadyScript found.
type Answer struct {
	Tools   map[string]string // tool -> path ("" missing)
	GHLogin bool
	Repo    bool
}

// ParseReady reads ReadyScript's output; ok is false when it did not finish.
func ParseReady(out string) (a Answer, ok bool) {
	a.Tools = map[string]string{}
	for _, line := range strings.Split(strings.ReplaceAll(out, "\x00", ""), "\n") {
		k, v, found := strings.Cut(strings.TrimSpace(line), "=")
		if !found {
			continue
		}
		v = strings.TrimSpace(v)
		switch {
		case strings.HasPrefix(k, "tool."):
			a.Tools[strings.TrimPrefix(k, "tool.")] = v
		case k == "gh.login":
			a.GHLogin = v == "ok"
		case k == "repo":
			a.Repo = v == "ok"
		case k == "ready":
			ok = v == "ok"
		}
	}
	return a, ok
}

// MissingFor says what the friend lacks for an island whose agent is
// agent: the tools (Base first), the GitHub login and the repo.
func (a Answer) MissingFor(agent string, tools []string, url string) []string {
	var out []string
	for _, t := range append(Base(agent), tools...) {
		switch p := a.Tools[t]; {
		case p == "":
			out = append(out, t+" is missing ("+ToolHint(t)+")")
		case strings.HasPrefix(p, "/mnt/"):
			out = append(out, t+" is only the Windows one ("+p+"); "+ToolHint(t))
		}
	}
	if a.Tools["gh"] != "" && !a.GHLogin {
		out = append(out, "GitHub is not logged in there (gh auth login)")
	}
	if url != "" && !a.Repo && a.Tools["git"] != "" {
		out = append(out, "it cannot reach the repo "+url+" (its GitHub login or ssh key)")
	}
	return out
}

var semverRe = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)`)

// OlderVersion reports whether theirs is an older x.y.z than ours (false
// when either is not one).
func OlderVersion(theirs, ours string) bool {
	t, o := semverRe.FindStringSubmatch(theirs), semverRe.FindStringSubmatch(ours)
	if t == nil || o == nil {
		return false
	}
	for i := 1; i <= 3; i++ {
		a, _ := strconv.Atoi(t[i])
		b, _ := strconv.Atoi(o[i])
		if a != b {
			return a < b
		}
	}
	return false
}
