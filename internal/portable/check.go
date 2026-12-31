package portable

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Level says what becomes of a finding when the machine dies.
type Level string

const (
	Lost  Level = "lost"  // gone with the machine
	Again Level = "again" // set up again on a new machine (a login, a secret)
	Safe  Level = "safe"  // travels, or is rebuilt
)

// Finding is one thing the check saw.
type Finding struct {
	Level  Level  `json:"level"`
	Kind   string `json:"kind"`
	Path   string `json:"path,omitempty"`
	Travel Travel `json:"travel,omitempty"`
	Holds  Holds  `json:"holds,omitempty"`
	Say    string `json:"say"`
}

// Island is an island's worktree as the check saw it (the bootstrap plan
// rebuilds the ones whose branch is pushed).
type Island struct {
	Session  string `json:"session"` // repo/name
	Worktree string `json:"worktree"`
	Branch   string `json:"branch,omitempty"`
	Dirty    int    `json:"dirty"`    // changed or new files not committed
	Unpushed int    `json:"unpushed"` // commits on no remote branch
	Err      string `json:"err,omitempty"`
}

// Report is what the check found.
type Report struct {
	Home       string    `json:"home"`
	VesselHome string    `json:"vessel_home,omitempty"`
	Friends    []string  `json:"friends"`
	Remote     string    `json:"harbor_remote,omitempty"`
	Islands    []Island  `json:"islands"`
	Findings   []Finding `json:"findings"`
}

// Lost is what would be lost if the machine died now.
func (r *Report) Lost() []Finding { return r.level(Lost) }

// Again is what a new machine needs set up again.
func (r *Report) Again() []Finding { return r.level(Again) }

func (r *Report) level(l Level) []Finding {
	var out []Finding
	for _, f := range r.Findings {
		if f.Level == l {
			out = append(out, f)
		}
	}
	return out
}

func (r *Report) add(l Level, kind, p string, k *Kind, format string, args ...any) {
	f := Finding{Level: l, Kind: kind, Path: p, Say: fmt.Sprintf(format, args...)}
	if k != nil {
		f.Travel, f.Holds = k.Travel, k.Holds
	}
	r.Findings = append(r.Findings, f)
}

// Git runs git in dir and returns its output (trimmed).
type Git func(dir string, args ...string) (string, error)

// RunGit runs the git on PATH: never asking for a password, never over the
// network (the check only reads local refs).
func RunGit(dir string, args ...string) (string, error) {
	c := exec.Command("git", append([]string{"-C", dir, "-c", "core.quotepath=false"}, args...)...)
	c.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0")
	out, err := c.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && len(ee.Stderr) > 0 {
			return "", fmt.Errorf("git %s: %s", args[0], strings.TrimSpace(lastLine(string(ee.Stderr))))
		}
		return "", fmt.Errorf("git %s: %w", args[0], err)
	}
	return strings.TrimSpace(string(out)), nil
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return lines[len(lines)-1]
}

// Options are what Check looks at.
type Options struct {
	Home       string // the program's home (~/.maren)
	VesselHome string // the vessel's own home (~/.vessel); "" skips it
	Git        Git    // nil: RunGit
}

// slack: a file written this soon after the last sync counts as synced
// (the sync itself writes the state file a moment after copying).
const slack = time.Minute

// Check looks at the home and says what would be lost if this machine died
// now, what a new machine sets up again, and what is safe. It only reads.
func Check(o Options) (*Report, error) {
	if o.Git == nil {
		o.Git = RunGit
	}
	fi, err := os.Stat(o.Home)
	if err != nil {
		return nil, fmt.Errorf("no home at %s: %w", o.Home, err)
	}
	if !fi.IsDir() {
		return nil, fmt.Errorf("%s is not a folder", o.Home)
	}
	c := checker{Options: o, r: &Report{Home: o.Home, VesselHome: o.VesselHome, Friends: []string{}, Islands: []Island{}}}
	if err := c.settings(); err != nil {
		return nil, err
	}
	c.harbor()
	c.crew()
	c.sessions()
	c.rebuild()
	c.table()
	c.vessel()
	return c.r, nil
}

type checker struct {
	Options
	r            *Report
	conversation bool      // the conversation goes to the harbor remote too
	lastMirror   time.Time // the newest copy given to a friend
	lastPush     time.Time // the last push to the harbor remote
}

func (c *checker) path(rel string) string { return filepath.Join(c.Home, filepath.FromSlash(rel)) }

func kindOf(p string) *Kind {
	for i := range Layout {
		if Layout[i].Path == p {
			return &Layout[i]
		}
	}
	return nil
}

// settings reads the friends, the harbor's remote and when it last synced.
func (c *checker) settings() error {
	hosts, err := readTOML(c.path(hostsFile))
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for k := range hosts {
		if rest, ok := strings.CutPrefix(k, "hosts."); ok {
			name := rest
			if strings.HasPrefix(name, `"`) {
				if end := strings.Index(name[1:], `"`); end >= 0 {
					name = name[1 : end+1]
				}
			} else {
				name, _, _ = strings.Cut(rest, ".")
			}
			if name != "" && !seen[name] {
				seen[name] = true
				c.r.Friends = append(c.r.Friends, name)
			}
		}
	}
	sort.Strings(c.r.Friends)
	cfg, err := readTOML(c.path(configFile))
	if err != nil {
		return err
	}
	c.r.Remote = withoutLogin(cfg["harbor_remote"]) // a token in a URL is never printed
	c.conversation = cfg["harbor_remote_conversation"] == "true"
	var st struct {
		Pushed     time.Time            `json:"pushed"`
		MirroredTo map[string]time.Time `json:"mirrored_to"`
	}
	if b, err := os.ReadFile(c.path(harborRemoteFile)); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	c.lastPush = st.Pushed
	for _, t := range st.MirroredTo {
		if t.After(c.lastMirror) {
			c.lastMirror = t
		}
	}
	return nil
}

// harbor: its repo, its conversation, marks and ledger.
func (c *checker) harbor() {
	dir := c.path(harborDir)
	k := kindOf("harbor")
	if isDir(dir) {
		c.harborRepo(dir, k)
	} else {
		c.r.add(Safe, "harbor", "harbor", k, "no harbor repo on this machine")
	}
	awake := true // as the program reads it: without the file, awake when it exists
	if b, err := os.ReadFile(c.path(harborWhereFile)); err == nil {
		var w struct {
			Awake bool `json:"awake"`
		}
		if json.Unmarshal(b, &w) == nil {
			awake = w.Awake
		}
	}
	if !awake {
		c.r.add(Safe, "conversation", harborAgentDir, kindOf(harborAgentDir),
			"the harbor is asleep here: its live conversation, marks and ledger are on the machine where it is awake")
		return
	}
	c.harborFiles()
}

func (c *checker) harborRepo(dir string, k *Kind) {
	if !isDir(filepath.Join(dir, ".git")) {
		c.r.add(Lost, "harbor", "harbor", k, "the harbor folder is not a git repo: none of it travels")
		return
	}
	if n, err := dirty(c.Git, dir); err != nil {
		c.r.add(Lost, "harbor", "harbor", k, "the harbor repo cannot be read: %v", err)
		return
	} else if n > 0 {
		c.r.add(Lost, "harbor", "harbor", k, "%s in the harbor not committed yet", plural(n, "changed file"))
	}
	remotes, _ := c.Git(dir, "remote")
	unpushed, err := unpushedCount(c.Git, dir)
	if err != nil {
		c.r.add(Lost, "harbor", "harbor", k, "the harbor repo cannot be read: %v", err)
		return
	}
	headTime := commitTime(c.Git, dir)
	switch {
	case unpushed == 0:
		c.r.add(Safe, "harbor", "harbor", k, "the harbor repo is on its remote")
	case !c.lastMirror.IsZero() && !headTime.After(c.lastMirror.Add(slack)):
		c.r.add(Safe, "harbor", "harbor", k, "%s of the harbor on no remote, but a friend got them (%s)",
			plural(unpushed, "commit"), c.lastMirror.Format(time.RFC3339))
	case strings.TrimSpace(remotes) == "":
		c.r.add(Lost, "harbor", "harbor", k, "the harbor repo has no remote, and no friend has its last %s", plural(unpushed, "commit"))
	default:
		c.r.add(Lost, "harbor", "harbor", k, "%s of the harbor on no remote and given to no friend", plural(unpushed, "commit"))
	}
}

// crewFiles are the files of a crew vessel that travel in the harbor's
// home/crew (the program's own list: purpose, manifest, map and voice).
var crewFiles = []string{"vessel.toml", "PURPOSE.md", "memory.md", "voice.log"}

// crew: the crew vessels travel as a copy in the harbor repo (home/crew),
// made when the harbor syncs. A file changed after its copy, or with no
// copy, is not in the harbor repo yet, so no push of the harbor has it.
// Times are compared, not content: the copy is scrubbed on the way.
func (c *checker) crew() {
	k := kindOf("vessels")
	dirs, _ := filepath.Glob(c.path("vessels/*"))
	sort.Strings(dirs)
	stayed := strings.ReplaceAll(strings.Join(lines(c.path(stayedFile)), "\n"), `\`, "/")
	var behind []string
	n := 0
	for _, d := range dirs {
		v := filepath.Base(d)
		for _, f := range crewFiles {
			src, err := os.Stat(filepath.Join(d, f))
			if err != nil || !src.Mode().IsRegular() || strings.Contains(stayed, v+"/"+f) {
				continue
			}
			n++
			cp, err := os.Stat(c.path("harbor/home/crew/" + v + "/" + f))
			if err != nil || src.ModTime().After(cp.ModTime().Add(slack)) {
				behind = append(behind, v+"/"+f)
			}
		}
	}
	switch {
	case n == 0:
	case len(behind) > 0:
		c.r.add(Lost, "crew", "vessels", k, "vessels: %s changed after the last copy into the harbor repo (home/crew): %s",
			plural(len(behind), "file"), short(behind, 6))
	default:
		c.r.add(Safe, "crew", "vessels", k, "vessels: every file is in the harbor repo (home/crew)")
	}
}

// harborFiles: the conversation, marks and ledger travel only to friends
// (the conversation also to the remote when that is allowed).
func (c *checker) harborFiles() {
	sync := c.lastMirror
	if c.conversation && c.lastPush.After(sync) {
		sync = c.lastPush
	}
	talk, talkTime := newestFile(c.path(harborAgentDir), ".jsonl")
	k := kindOf(harborAgentDir)
	switch {
	case talk == "":
		c.r.add(Safe, "conversation", harborAgentDir, k, "the harbor has no conversation here")
	case len(c.r.Friends) == 0 && !c.conversation:
		c.r.add(Lost, "conversation", harborAgentDir, k, "the harbor's conversation (%s) is only here: no friend, and it does not go to the remote", ago(talkTime))
	case talkTime.After(sync.Add(slack)):
		c.r.add(Lost, "conversation", harborAgentDir, k, "the harbor's conversation changed %s, after its last sync (%s)", ago(talkTime), when(sync))
	default:
		c.r.add(Safe, "conversation", harborAgentDir, k, "the harbor's conversation was synced %s", when(sync))
	}
	for _, rel := range []string{harborMarks, harborLedger} {
		fi, err := os.Stat(c.path(rel))
		k := kindOf(rel)
		switch {
		case err != nil:
			continue
		case len(c.r.Friends) == 0:
			c.r.add(Lost, "harbor", rel, k, "%s: only here (no friend, and never on the remote)", k.What)
		case fi.ModTime().After(c.lastMirror.Add(slack)):
			c.r.add(Lost, "harbor", rel, k, "%s changed %s, after the last copy to a friend (%s)", k.What, ago(fi.ModTime()), when(c.lastMirror))
		default:
			c.r.add(Safe, "harbor", rel, k, "%s: a friend has the latest", k.What)
		}
	}
}

// sessions: every island's worktree (commits and changes) and its state.
func (c *checker) sessions() {
	files, _ := filepath.Glob(c.path(sessionsDir))
	sort.Strings(files)
	var talks []string
	for _, f := range files {
		s, err := readTOML(f)
		if err != nil {
			continue
		}
		name := s["repo"] + "/" + s["name"]
		if s["repo"] == "" || s["name"] == "" {
			name = strings.Replace(filepath.Base(filepath.Dir(f)), ".", "/", 1)
		}
		if name == "harbor/harbor" || name == "sea/sea" || s["moved_to"] != "" {
			continue // the harbor and the sea are looked at on their own; a moved session lives elsewhere
		}
		wt := s["worktree"]
		if wt == "" || !isDir(wt) {
			continue // landed and washed away, or never had one
		}
		if _, err := os.Stat(filepath.Join(wt, ".git")); err != nil {
			if n := count(wt); n > 0 {
				c.r.add(Lost, "island", wt, kindOf("worktrees"), "%s: its folder is no longer a git worktree; %s only here", name, plural(n, "file"))
			}
			continue
		}
		talks = append(talks, name)
		is := Island{Session: name, Worktree: wt, Branch: s["branch"]}
		var err1, err2 error
		is.Dirty, err1 = dirty(c.Git, wt)
		is.Unpushed, err2 = unpushedCount(c.Git, wt)
		if err := errors.Join(err1, err2); err != nil {
			is.Err = err.Error()
		}
		c.r.Islands = append(c.r.Islands, is)
		var gaps []string
		if is.Dirty > 0 {
			gaps = append(gaps, plural(is.Dirty, "file")+" not committed")
		}
		if is.Unpushed > 0 {
			gaps = append(gaps, plural(is.Unpushed, "commit")+" on no remote")
		}
		k := kindOf("worktrees")
		switch {
		case is.Err != "":
			c.r.add(Lost, "island", wt, k, "%s: its worktree cannot be read: %s", name, is.Err)
		case len(gaps) > 0:
			c.r.add(Lost, "island", wt, k, "%s: %s", name, strings.Join(gaps, ", "))
		default:
			c.r.add(Safe, "island", wt, k, "%s: everything pushed (%s)", name, is.Branch)
		}
	}
	if len(talks) > 0 {
		c.r.add(Lost, "sessions", "vessels", kindOf(sessionsDir),
			"the conversations and prompts of %s live only here: %s", plural(len(talks), "open island"), short(talks, 6))
	}
}

// table: the kinds that travel or not by their place alone.
func (c *checker) table() {
	for i := range Layout {
		k := &Layout[i]
		if handled[k.Path] {
			continue
		}
		var names []string // of the * in the path
		n := 0
		for _, p := range c.matches(k.Path) {
			if m := count(p); m > 0 {
				n += m
				rel, _ := filepath.Rel(c.Home, p)
				if parts := strings.Split(filepath.ToSlash(rel), "/"); len(parts) > 1 {
					names = append(names, parts[1])
				}
			}
		}
		if n == 0 {
			continue
		}
		rel, p := k.Path, c.path(k.Path)
		what := k.What
		if strings.Contains(k.Path, "*") {
			what += " (" + short(names, 6) + ")"
		}
		switch k.Travel {
		case None:
			c.r.add(Lost, "file", rel, k, "%s: only here%s", what, files(p, n))
		case Sync:
			if len(c.r.Friends) == 0 {
				c.r.add(Lost, "file", rel, k, "%s: only here (no friend to sync with)", what)
			} else {
				c.r.add(Safe, "file", rel, k, "%s: friends have it after a memory sync", what)
			}
		case Setup:
			c.r.add(Again, "file", rel, k, "%s: set up again on a new machine, never copied", what)
		default:
			c.r.add(Safe, "file", rel, k, "%s: %s", what, k.Travel)
		}
	}
}

// vessel: the vessel's own home (waits, currents) lives only here.
func (c *checker) vessel() {
	if c.VesselHome == "" || !isDir(c.VesselHome) {
		return
	}
	var names []string
	for _, n := range []string{"timekeeper.json", "currents"} {
		if count(filepath.Join(c.VesselHome, n)) > 0 {
			names = append(names, n)
		}
	}
	if len(names) > 0 {
		c.r.Findings = append(c.r.Findings, Finding{Level: Lost, Kind: "vessel", Path: c.VesselHome, Travel: None,
			Say: "the vessel's home (" + strings.Join(names, ", ") + "): only here"})
	}
}

// matches expands a layout path (one * for one name) in the home.
func (c *checker) matches(p string) []string {
	if !strings.Contains(p, "*") {
		if _, err := os.Stat(c.path(p)); err == nil {
			return []string{c.path(p)}
		}
		return nil
	}
	m, _ := filepath.Glob(c.path(p))
	sort.Strings(m)
	return m
}

// dirty counts the changed and new (not ignored) files in a worktree.
func dirty(git Git, dir string) (int, error) {
	out, err := git(dir, "status", "--porcelain")
	if err != nil {
		return 0, err
	}
	if out == "" {
		return 0, nil
	}
	return len(strings.Split(out, "\n")), nil
}

// unpushedCount counts the commits of HEAD on no remote-tracking branch
// (as last fetched: the check never goes over the network).
func unpushedCount(git Git, dir string) (int, error) {
	if _, err := git(dir, "rev-parse", "--verify", "-q", "HEAD"); err != nil {
		return 0, nil // no commit yet
	}
	out, err := git(dir, "rev-list", "--count", "HEAD", "--not", "--remotes")
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(out)
}

func commitTime(git Git, dir string) time.Time {
	out, err := git(dir, "log", "-1", "--format=%cI")
	if err != nil {
		return time.Time{}
	}
	t, _ := time.Parse(time.RFC3339, out)
	return t
}

// newestFile is the newest file under dir ending in ext (files kept aside
// after a talk on two machines are not the conversation).
func newestFile(dir, ext string) (string, time.Time) {
	var best string
	var bt time.Time
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ext) || strings.Contains(d.Name(), ".aside-") {
			return nil
		}
		if fi, err := d.Info(); err == nil && fi.ModTime().After(bt) {
			best, bt = p, fi.ModTime()
		}
		return nil
	})
	return best, bt
}

// count is the number of files in p (1 for a non-empty file), up to 10000.
func count(p string) int {
	fi, err := os.Stat(p)
	if err != nil {
		return 0
	}
	if !fi.IsDir() {
		if fi.Size() == 0 {
			return 0
		}
		return 1
	}
	n := 0
	_ = filepath.WalkDir(p, func(_ string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		if !d.IsDir() {
			n++
			if n >= 10000 {
				return fs.SkipAll
			}
		}
		return nil
	})
	return n
}

func empty(dir string) bool { return count(dir) == 0 }

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

func files(p string, n int) string {
	if fi, err := os.Stat(p); err == nil && fi.IsDir() {
		return " (" + plural(n, "file") + ")"
	}
	return ""
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return strconv.Itoa(n) + " " + word + "s"
}

func short(names []string, max int) string {
	if len(names) <= max {
		return strings.Join(names, ", ")
	}
	return strings.Join(names[:max], ", ") + fmt.Sprintf(" and %d more", len(names)-max)
}

// now is the clock the texts use (tests set it).
var now = time.Now

func ago(t time.Time) string {
	d := now().Sub(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh %dm ago", int(d.Hours()), int(d.Minutes())%60)
	}
	return fmt.Sprintf("%dd ago", int(d.Hours()/24))
}

func when(t time.Time) string {
	if t.IsZero() {
		return "never"
	}
	return ago(t)
}
