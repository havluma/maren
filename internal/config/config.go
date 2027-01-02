// Package config loads maren's global configuration, agent definitions and
// session templates, and merges them with per-repository settings.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

// FileRule describes a local (usually uncommitted) file that should be
// copied or linked into a session worktree, e.g. appsettings.Test.json.
type FileRule struct {
	// From is the source path. Relative paths resolve against the repo's main
	// checkout. Placeholders such as {repo_home} are expanded.
	From string `toml:"from"`
	// To is the destination relative to the worktree. Defaults to From.
	To string `toml:"to"`
	// Mode is "copy" (default) or "link".
	Mode string `toml:"mode"`
}

// Template is the default pattern for new sessions.
type Template struct {
	Description string `toml:"description"`
	Branch      string `toml:"branch"`
	Base        string `toml:"base"`
	Worktree    *bool  `toml:"worktree"`
	Prompt      string `toml:"prompt"`
	// Model is the default agent model for new sessions of this template,
	// e.g. "sonnet" (the newest Sonnet), "claude-sonnet-5-6" or "opus:high".
	Model string            `toml:"model"`
	Setup []string          `toml:"setup"`
	Env   map[string]string `toml:"env"`
	Files []FileRule        `toml:"files"`
	// GitHub: branch pattern and first prompt for sessions started from an
	// issue or a pull request.
	IssueBranch string `toml:"issue_branch"`
	IssuePrompt string `toml:"issue_prompt"`
	PRPrompt    string `toml:"pr_prompt"`
	// ReviewPrompt is what 'maren review' asks the agent (default: look for
	// bugs, edge cases, tests and leftovers, then fix and run tests).
	ReviewPrompt string `toml:"review_prompt"`
}

// Global is ~/.maren/config.toml.
type Global struct {
	// Name overrides the name maren shows (console, help, agents); empty =
	// the current era in ~/.maren/sea/names.md (see package name).
	Name            string   `toml:"name"`
	DefaultTemplate string   `toml:"default_template"`
	WorktreeRoot    string   `toml:"worktree_root"`
	Shell           []string `toml:"shell"`
	Editor          string   `toml:"editor"`
	Theme           string   `toml:"theme"`  // "dark" (default) or "light" terminal background; any other value is dark
	Person          string   `toml:"person"` // the name the console shows for you in block heads (default "you")
	// MCPKeys are the keyring keys each vessel's [[mcp]] headers may have, by vessel name
	// ([mcp_keys] harbor = ["guide-harbor"]): a vessel writes its own vessel.toml, not
	// this file, so a key not listed here for it is never read for it.
	MCPKeys map[string][]string `toml:"mcp_keys"`
	// The models of the steps of an auto run (maren auto-run): work and review,
	// e.g. "opus" for the work and "haiku" for review. Empty = the
	// session's model, as before.
	AutoWorkModel   string `toml:"auto_work_model"`
	AutoReviewModel string `toml:"auto_review_model"`
	// AutoPR is how an auto run opens its pull request: "ready" (default:
	// ready for review when work and review passed; a draft only
	// when something is not finished) or "draft" (always a draft).
	AutoPR string `toml:"auto_pr"`
	// HarborCatchup: a short catch-up from the harbor the first time maren
	// opens each day (default on; false turns it off).
	HarborCatchup *bool `toml:"harbor_catchup"`
	// Harbor is where the harbor lives: a folder here (default <home>/harbor) or
	// "<friend>:<path>" on a friend, reached by ssh.
	Harbor string `toml:"harbor"`
	// HarborsAlso are more harbors ("<friend>:<path>") the console follows and gives the captain's
	// words to, next to the harbor; empty: only the harbor.
	HarborsAlso []string `toml:"harbors_also"`
	// HarborRemote is the private git remote the harbor repo (and its
	// conversation, secrets stripped) is pushed to after each change and
	// fetched from when it wakes on a machine; "none" keeps it on the
	// machines (the friends) only. Empty: not configured, the same as
	// "none".
	HarborRemote string `toml:"harbor_remote"`
	// HarborRemoteConversation also puts the harbor's conversation (secrets
	// stripped) in harbor_remote. Default off: it can hold customer details
	// pasted in, and those never go to GitHub; the conversation travels only
	// between your own machines (the friends).
	HarborRemoteConversation bool `toml:"harbor_remote_conversation"`
	// HarborStructure is the git repo of the harbor's structure (its base
	// instructions, default view and general skills, no one's life in
	// them): maren keeps a clone of it in structure/harbor and the tide
	// updates it. Empty: not configured (no structure is cloned).
	HarborStructure string `toml:"harbor_structure"`
	// HarborListen: what maren sees happen (a PR merged, checks red or
	// green, an island asks, a deckhand back, a wait met, a friend back)
	// wakes the harbor for a short turn of its own (default on; false: it
	// only answers when spoken to); within seconds, one turn at a time.
	HarborListen *bool `toml:"harbor_listen"`
	// IdleNews: an island that works (or runs on its own) but has had no
	// activity this long, with no wait set, is news for the harbor
	// (default 3h; "0": never, #192).
	IdleNews string `toml:"idle_news"`
	// HarborOarWait and HarborOarLimit are the harbor's time limits on the
	// oar (#166): a turn in which nothing moves for HarborOarWait (default
	// 90s: no word from the model, no tool, no compaction) or that runs
	// longer than HarborOarLimit (default 10m) is stopped and the console
	// says why; nothing else takes the turn.
	HarborOarWait  string `toml:"harbor_oar_wait"`
	HarborOarLimit string `toml:"harbor_oar_limit"`
	// HarborBranchMax is how many threads of the harbor run at once at most
	// (its turn and its branches: the captain's messages and news answered beside
	// it), and HarborBranchBurst how many news branches begin in a minute at
	// most. Both open (no limit) when empty or "open".
	HarborBranchMax   string `toml:"harbor_branch_max"`
	HarborBranchBurst string `toml:"harbor_branch_burst"`
	// HarborRestAbove and HarborRestIdle are the harbor's nightly rest
	// on the oar (#211): when its conversation is above HarborRestAbove
	// tokens (default 100k; "none": never) and the user has said nothing
	// to it for HarborRestIdle (default 2h), or the machine slept, it gets
	// a fresh start by itself. A rest the harbor asks for itself works at
	// any size.
	HarborRestAbove string `toml:"harbor_rest_above"`
	HarborRestIdle  string `toml:"harbor_rest_idle"`
	// OarWait and OarLimit are the same time limits for every other vessel
	// on the oar (#171: islands and deckhands): a turn
	// in which nothing moves for OarWait (default 2m; a tool that runs
	// does not count as quiet) or that runs longer than OarLimit (default
	// 2h for islands and deckhands) is
	// stopped and says why; nothing else takes the turn.
	OarWait  string `toml:"oar_wait"`
	OarLimit string `toml:"oar_limit"`
	// HarborLands: in repos the harbor rules (owner = "harbor"), an
	// island whose PR is ready, green and asks nothing is landed by a
	// deckhand without anyone asking (default on; false turns it off).
	HarborLands *bool `toml:"harbor_lands"`
	// HarborCheck: what the harbor's answer claims of pull requests
	// (merged, green) and maren's versions (staged, installed) is checked
	// before you read it; a false claim gets a line under the answer
	// (default on; false turns it off).
	HarborCheck *bool `toml:"harbor_check"`
	// HarborLiveVessel: the harbor's turns run in its own folder as `vessel live <harbor>`
	// (kind harbor; its run/ there), not through maren's harbor loop (default off).
	HarborLiveVessel *bool `toml:"harbor_live_vessel"`
	// The sea (maren's own presence): Sea = false puts it to sleep for good;
	Sea *bool `toml:"sea"`
	// The tide rolls in by itself: TideAuto (default on when a repo named
	// "maren" is registered) lets the maren server land maren islands that are
	// done (PR open, CI green; a draft waits unless auto_pr = draft) after
	// the tide-safety checks pass, and build a tide; TideQuiet is how long
	// no agent may have worked on maren before it does (default 15m).
	TideAuto  *bool  `toml:"tide_auto"`
	TideQuiet string `toml:"tide_quiet"`
	// TideDeps lets the tide keep maren's Go modules and toolchain newest
	// once a day (default on with tide_auto; false turns it off).
	TideDeps *bool `toml:"tide_deps"`
	// TideFullCheck brings back the slow lane (#226): landing merges
	// locally and runs go test and the console's end-to-end tests again
	// (the tide), and a deckhand lands what the harbor rules. Default
	// false: a green CI is enough, PRs land at once on GitHub and the
	// tide only builds, runs a smoke run and swaps.
	TideFullCheck *bool `toml:"tide_full_check"`
	// TideNeverTrim are vessel names the daily trim never removes (nor
	// their archived folders), next to the harbor, which is always kept:
	// e.g. tide_never_trim = ["webapp", "shop"]. Empty: only the harbor.
	TideNeverTrim []string `toml:"tide_never_trim"`
	// IslandPlace is where 'maren spawn --auto' (whoever runs it) places a
	// new island: "home" (default: this machine), "auto" (a friend
	// that is well and ready for the repo, else home) or "friend" (only a
	// friend that is well and ready; else no island). --friend <name> wins.
	IslandPlace string `toml:"island_place"`
	// ConsoleHeight is how much of the screen the console takes over a
	// session: "full", "half" or a percentage like "60%" (default).
	ConsoleHeight string `toml:"console_height"`
	// ConsoleWidth draws the console in a centred column of that many
	// columns when the terminal is wider (e.g. "120"); "full" or unset: the
	// whole width. The console's 'width 120' / 'width full' set it.
	ConsoleWidth string `toml:"console_width"`
	// WashLanded washes a landed island away as soon as it is safe, at the
	// server's next look after its PR merged (the rules of wash:
	// nothing uncommitted or unpushed, not in use), and a friend's at each friend round
	// (default on; false: they wait for a tide or wash).
	WashLanded *bool `toml:"wash_landed"`
	// ChoreMaxTokens is how many tokens a deckhand's chore may use on the
	// oar ("2M", "500k", "none"; empty: 2M). At the limit it stops cleanly
	// and reports what is done and what is left.
	ChoreMaxTokens string `toml:"chore_max_tokens"`
	// Vessels are the vessels the console listens to besides the harbor itself:
	// name = the vessel's folder (a vessel.toml and its voice.log; maren vessels
	// add). What they say shows in the console's stream.
	Vessels map[string]string `toml:"vessels"`
	// RemoteVessels are vessels that run elsewhere: name = address
	// (maren config set vessel.<name>.url). 'maren say <name>' posts to it.
	RemoteVessels map[string]string `toml:"remote_vessels"`
	// A vessel's model is its vessel.toml's ([needs] model, [provider]);
	// maren keeps none (WINDOW 11: roles, harbor_model, agent_driver and
	// providers are gone; old lines in the file are ignored).
	Templates map[string]Template `toml:"templates"`
}

// DefaultChoreMaxTokens is a chore's token limit when chore_max_tokens
// is not set.
const DefaultChoreMaxTokens = 2_000_000

// ParseTokens reads a token count: "2M", "1.5m", "500k", "800000";
// "none" (or "off", "0") is no limit, -1.
func ParseTokens(v string) (int, error) {
	s := strings.ToLower(strings.TrimSpace(v))
	switch s {
	case "none", "off", "no", "0", "unlimited":
		return -1, nil
	}
	mult := 1.0
	switch {
	case strings.HasSuffix(s, "m"):
		mult, s = 1e6, strings.TrimSuffix(s, "m")
	case strings.HasSuffix(s, "k"):
		mult, s = 1e3, strings.TrimSuffix(s, "k")
	}
	f, err := strconv.ParseFloat(strings.ReplaceAll(strings.ReplaceAll(s, "_", ""), ",", ""), 64)
	if err != nil || f*mult < 1000 {
		return 0, fmt.Errorf("chore_max_tokens: use a count like 2M or 500k (at least 1k), or none; not %q", v)
	}
	return int(f * mult), nil
}

// ChoreTokens is a chore's token limit (-1: none): chore_max_tokens, else
// DefaultChoreMaxTokens (also when the setting cannot be read).
func (g *Global) ChoreTokens() int {
	if g == nil || strings.TrimSpace(g.ChoreMaxTokens) == "" {
		return DefaultChoreMaxTokens
	}
	n, err := ParseTokens(g.ChoreMaxTokens)
	if err != nil {
		return DefaultChoreMaxTokens
	}
	return n
}

// DefaultHarborRestAbove is the conversation size (tokens) above which
// the harbor rests by itself at night when harbor_rest_above is not set:
// below the oar's own compaction (150k), so the nightly rest does happen.
const DefaultHarborRestAbove = 100_000

// DefaultHarborRestIdle is how long the user says nothing to the harbor
// before it rests by itself, when harbor_rest_idle is not set.
const DefaultHarborRestIdle = 2 * time.Hour

// HarborRestTokens is the size above which the harbor rests by itself
// (-1: never): harbor_rest_above, else DefaultHarborRestAbove (also when
// the setting cannot be read).
func (g *Global) HarborRestTokens() int {
	if g == nil || strings.TrimSpace(g.HarborRestAbove) == "" {
		return DefaultHarborRestAbove
	}
	n, err := ParseTokens(g.HarborRestAbove)
	if err != nil {
		return DefaultHarborRestAbove
	}
	return n
}

// HarborRestIdleTime is how long the user is quiet before the harbor rests
// by itself: harbor_rest_idle, else DefaultHarborRestIdle (also when it
// cannot be read or is not positive).
func (g *Global) HarborRestIdleTime() time.Duration {
	if g == nil {
		return DefaultHarborRestIdle
	}
	d, err := time.ParseDuration(strings.TrimSpace(g.HarborRestIdle))
	if err != nil || d <= 0 {
		return DefaultHarborRestIdle
	}
	return d
}

// HarborRemoteURL is where the harbor repo is pushed ("" for none): only
// what harbor_remote says. Unset, "none" or "off": not configured, the
// harbor stays on your machines.
func (g *Global) HarborRemoteURL() string {
	switch v := strings.TrimSpace(g.HarborRemote); {
	case strings.EqualFold(v, "none") || strings.EqualFold(v, "off"):
		return ""
	default:
		return v
	}
}

// HarborStructureURL is where the harbor's structure is cloned from: only
// what harbor_structure says ("" when unset: not configured).
func (g *Global) HarborStructureURL() string {
	return strings.TrimSpace(g.HarborStructure)
}

// NeverTrim is the vessel names the daily trim never removes: the harbor,
// always, and those in tide_never_trim.
func (g *Global) NeverTrim() map[string]bool {
	never := map[string]bool{"harbor": true}
	for _, n := range g.TideNeverTrim {
		if n = strings.TrimSpace(n); n != "" {
			never[n] = true
		}
	}
	return never
}

func GlobalPath() string { return filepath.Join(Home(), "config.toml") }

// VesselsDir is the one home of every vessel: vessels/<name> (CLEANUP step 10).
func VesselsDir() string { return filepath.Join(Home(), "vessels") }
func ReposDir() string   { return filepath.Join(Home(), "repos") }
func ArchiveDir() string { return filepath.Join(Home(), "archive") }

// ExpandHome expands a leading ~ to the user's home directory.
func ExpandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		uh, _ := os.UserHomeDir()
		return filepath.Join(uh, p[1:])
	}
	return p
}

// Render replaces {key} placeholders in s.
func Render(s string, vars map[string]string) string {
	if !strings.Contains(s, "{") {
		return s
	}
	pairs := make([]string, 0, len(vars)*2)
	for k, v := range vars {
		pairs = append(pairs, "{"+k+"}", v)
	}
	return strings.NewReplacer(pairs...).Replace(s)
}

func boolPtr(b bool) *bool { return &b }

// Defaults for GitHub-based sessions.
const (
	DefaultIssueBranch = "issue/{issue}-{slug}"
	DefaultIssuePrompt = `You are working on GitHub issue #{issue}: {issue_title}
{issue_url}

{issue_body}

{goal_line}Start by reading the relevant code, then propose a short plan before editing.
Use 'gh issue view {issue} --comments' if you need the discussion.`
	DefaultPRPrompt = `You are continuing work on pull request #{pr}: {pr_title}
{pr_url}
Branch {branch} -> {base}

{pr_body}

{goal_line}Review the current state (git log, 'gh pr view {pr} --comments', 'gh pr checks {pr}')
and summarise what is left to do before changing anything.`
)

func builtinTemplates() map[string]Template {
	return map[string]Template{
		"default": {
			Description: "Worktree on branch <era>/<name> (e.g. maren/<name>); first prompt is the goal",
			Branch:      "{era}/{name}",
			Worktree:    boolPtr(true),
			Prompt:      "{goal}",
			IssueBranch: DefaultIssueBranch,
			IssuePrompt: DefaultIssuePrompt,
			PRPrompt:    DefaultPRPrompt,
		},
	}
}

// LoadGlobal reads ~/.maren/config.toml (if present) on top of built-in defaults.
func LoadGlobal() (*Global, error) {
	g := &Global{}
	if _, err := toml.DecodeFile(GlobalPath(), g); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("reading %s: %w", GlobalPath(), err)
	}
	templates := builtinTemplates()
	for name, t := range g.Templates {
		templates[name] = mergeTemplate(templates[name], t)
	}
	g.Templates = templates
	if g.WorktreeRoot == "" {
		g.WorktreeRoot = filepath.Join(Home(), "worktrees")
	}
	g.WorktreeRoot = ExpandHome(g.WorktreeRoot)
	if len(g.Shell) == 0 {
		if runtime.GOOS == "windows" {
			g.Shell = []string{"cmd", "/C"}
		} else {
			g.Shell = []string{"sh", "-c"}
		}
	}
	return g, nil
}

// mergeTemplate overlays src on dst: scalars and lists override when set,
// env is merged per key and files are appended.
func mergeTemplate(dst, src Template) Template {
	set := func(d *string, s string) {
		if s != "" {
			*d = s
		}
	}
	set(&dst.Description, src.Description)
	set(&dst.Branch, src.Branch)
	set(&dst.Base, src.Base)
	set(&dst.Prompt, src.Prompt)
	set(&dst.IssueBranch, src.IssueBranch)
	set(&dst.IssuePrompt, src.IssuePrompt)
	set(&dst.PRPrompt, src.PRPrompt)
	set(&dst.ReviewPrompt, src.ReviewPrompt)
	if src.Worktree != nil {
		dst.Worktree = src.Worktree
	}
	if src.Model != "" {
		dst.Model = src.Model
	}
	if src.Setup != nil {
		dst.Setup = src.Setup
	}
	dst.Env = mergeEnv(dst.Env, src.Env)
	dst.Files = append(append([]FileRule{}, dst.Files...), src.Files...)
	return dst
}

func mergeEnv(maps ...map[string]string) map[string]string {
	out := map[string]string{}
	for _, m := range maps {
		for k, v := range m {
			out[k] = v
		}
	}
	return out
}

// Effective is the fully merged configuration for one session.
type Effective struct {
	TemplateName string
	Template     Template
	Files        []FileRule
	Env          map[string]string
	Setup        []string
}

// DefaultTemplateFor picks the default template name for a repo.
func (g *Global) DefaultTemplateFor(r *Repo) string {
	for _, n := range []string{r.Personal.DefaultTemplate, r.Shared.DefaultTemplate, g.DefaultTemplate} {
		if n != "" {
			return n
		}
	}
	return "default"
}

// Resolve merges global, shared (committed) and personal repo settings
// for the given template name. Personal settings win.
func (g *Global) Resolve(r *Repo, name string) (*Effective, error) {
	var t Template
	found := false
	for _, src := range []map[string]Template{g.Templates, r.Shared.Templates, r.Personal.Templates} {
		if v, ok := src[name]; ok {
			t = mergeTemplate(t, v)
			found = true
		}
	}
	if !found {
		return nil, fmt.Errorf("unknown template %q (available: %s)", name, strings.Join(g.TemplateNames(r), ", "))
	}
	e := &Effective{
		TemplateName: name,
		Template:     t,
		Env:          mergeEnv(r.Shared.Env, r.Personal.Env, t.Env),
	}
	e.Files = append(append(append(e.Files, r.Shared.Files...), r.Personal.Files...), t.Files...)
	e.Setup = append(append(append(e.Setup, r.Shared.Setup...), r.Personal.Setup...), t.Setup...)
	if e.Template.IssueBranch == "" {
		e.Template.IssueBranch = DefaultIssueBranch
	}
	if e.Template.IssuePrompt == "" {
		e.Template.IssuePrompt = DefaultIssuePrompt
	}
	if e.Template.PRPrompt == "" {
		e.Template.PRPrompt = DefaultPRPrompt
	}
	return e, nil
}

// Slug turns a title into a short branch/name-friendly string.
func Slug(s string, max int) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		ok := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if ok {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
		if b.Len() >= max {
			break
		}
	}
	return strings.Trim(b.String(), "-")
}

// TemplateNames lists all template names visible for a repo.
func (g *Global) TemplateNames(r *Repo) []string {
	seen := map[string]bool{}
	for _, src := range []map[string]Template{g.Templates, r.Shared.Templates, r.Personal.Templates} {
		for n := range src {
			seen[n] = true
		}
	}
	out := make([]string, 0, len(seen))
	for n := range seen {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}
