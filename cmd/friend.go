package cmd

// Friends are the hosts: open water next to our sea (a WSL distribution, a
// machine over ssh), part of us. maren looks after them quietly: it knows
// how each one is, keeps them current, and protects them (no heavy work on
// a friend that is low on disk or busy, nothing left behind, landed
// sessions washed away like ours). See internal/hosts/care.go.

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"text/tabwriter"
	"time"

	"github.com/havluma/maren/internal/git"
	"github.com/havluma/maren/internal/hosts"
	"github.com/havluma/maren/internal/keyring"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

const (
	friendCareEvery = 30 * time.Minute // how often the harbor runs friend care ([every], 30m)
	friendLookTime  = 25 * time.Second // one look may take this long
	// friendAsleepGap: when the last look is older than this, this machine
	// slept (or maren did not run), so a first look that fails says nothing
	// about the friend: the network is often not back yet
	friendAsleepGap = friendCareEvery + 15*time.Minute
)

// runOnFriend runs a script (ssh/wsl) and gives up after d, so a look never
// hangs and nothing of ours keeps running here. Tests stand in for it.
var runOnFriend = func(h *hosts.Host, script string, d time.Duration) (string, string, error) {
	c, err := h.Script(script, false)
	if err != nil {
		return "", "", err
	}
	return runTimed(c, d)
}

func runTimed(c *exec.Cmd, d time.Duration) (string, string, error) {
	var out, errb bytes.Buffer
	c.Stdout, c.Stderr = &out, &errb
	if err := c.Start(); err != nil {
		return "", "", err
	}
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	select {
	case err := <-done:
		return out.String(), errb.String(), err
	case <-time.After(d):
		_ = c.Process.Kill()
		<-done
		return out.String(), errb.String(), fmt.Errorf("no answer within %s", d)
	}
}

// probeFriend takes one look at a friend: is it there, which maren, how
// much disk, how busy.
//
// A friend with several addresses has every one tried (the ways: which
// works now, and why the others do not; a failed one is tried again at the
// next look), and the first that works is used. When none answers because
// this machine is offline, the look says so instead of calling it silent.
func probeFriend(h *hosts.Host) hosts.Health {
	many := h.Type == "ssh" && len(h.Addresses()) > 1
	var ways []hosts.Way
	via := ""
	if many {
		ways = h.TryWays()
		if via = hosts.FirstWay(ways); via == "" {
			hosts.ForgetRoute(h.Name)
			return unreached(hosts.Health{Ways: ways, Problem: waysProblem(h, ways)}, ways)
		}
		h.Use(via)
	}
	out, stderr, err := runOnFriend(h, h.ProbeScript(), friendLookTime)
	hl, ok := hosts.ParseProbe(out)
	if !ok {
		if err == nil {
			err = errors.New("no answer")
		}
		problem := hostProblem(h, stderr, err).Error()
		if many {
			hosts.ForgetRoute(h.Name)
		}
		if h.Type == "ssh" && !many {
			return unreached(hosts.Health{Problem: problem}, []hosts.Way{{Why: hosts.WhyFailed(stderr, err)}})
		}
		return hosts.Health{Ways: ways, Via: via, Problem: problem}
	}
	hl.Reachable = true
	hl.Via = via
	hl.Ways = ways
	if hl.Version == "" {
		hl.Problem = say("maren is not installed there (maren friend setup " + h.Name + ")")
	}
	return hl
}

// unreached is a look that reached nothing; when this machine is offline
// it says that, not that the friend is silent.
func unreached(hl hosts.Health, ways []hosts.Way) hosts.Health {
	if hosts.NoNetwork(ways) {
		hl.Offline = true
		hl.Problem = "this machine is offline"
	}
	return hl
}

// waysProblem is why none of a friend's ways answered, short, with what to
// do when it is the same for all (e.g. a host key not trusted yet).
func waysProblem(h *hosts.Host, ways []hosts.Way) string {
	labels := hosts.WayLabels(ways)
	parts := make([]string, len(ways))
	same := true
	for i, w := range ways {
		parts[i] = labels[i] + " " + w.State()
		same = same && w.Why == ways[0].Why
	}
	s := "none answered: " + strings.Join(parts, ", ")
	if same {
		switch ways[0].Why {
		case "host key unknown", "no key login":
			s += "; ssh to it once by hand to accept its key"
		}
	}
	return s
}

// wantedVersion is the maren friends should run: the tide that waits to
// come in, or this one.
func wantedVersion() string {
	if v := readyTide(); v != "" {
		return v
	}
	return version
}

var describeRe = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)(?:-(\d+)-g[0-9a-f]+)?(?:-dirty)?$`)

// olderMaren reports whether theirs is behind ours. Versions are git
// describe names (v1.2.3, v1.2.3-4-gabcdef0) of one line of history, so
// the tag and the commits after it order them; anything else (a dev build)
// is never called old: maren does not guess, and never brings an older one.
func olderMaren(theirs, ours string) bool {
	t, o := describeRe.FindStringSubmatch(theirs), describeRe.FindStringSubmatch(ours)
	if t == nil || o == nil || theirs == ours {
		return false
	}
	for i := 1; i <= 4; i++ {
		a, _ := strconv.Atoi(t[i])
		b, _ := strconv.Atoi(o[i])
		if a != b {
			return a < b
		}
	}
	return false
}

// versionRev is the git revision a version was built from ("" when it
// cannot be built again: a dirty or unstamped build).
func versionRev(ver string) string {
	if strings.HasSuffix(ver, "-dirty") || describeRe.FindStringSubmatch(ver) == nil {
		return ""
	}
	if i := strings.LastIndex(ver, "-g"); i > 0 {
		return ver[i+2:]
	}
	return ver // a tag
}

// lookedAt remembers what one look saw.
func lookedAt(c map[string]*hosts.Friend, name string, hl hosts.Health, now time.Time) *hosts.Friend {
	f := hosts.Of(c, name)
	prev := f.Health
	if !hl.Reachable && !hl.Offline && !prev.Checked.IsZero() && now.Sub(prev.Checked) > friendAsleepGap {
		// no look for a long while: it was this machine that was away, so
		// the friend is not called silent until the next look says so
		hl.Offline = true
		hl.Problem = "this machine was asleep or away"
	}
	if hl.Reachable {
		if !prev.Reachable && !prev.Offline && !prev.LastSeen.IsZero() && now.Sub(prev.LastSeen) > time.Hour {
			f.Note(now, "came back after "+strings.TrimSuffix(hosts.Ago(now, prev.LastSeen), " ago")+" away")
		}
		hl.LastSeen = now
	} else {
		hl.LastSeen = prev.LastSeen
		if hl.Version == "" {
			hl.Version = prev.Version
		}
	}
	if hl.Swept > 0 {
		f.Note(now, fmt.Sprintf("swept %d leftover file(s) of an interrupted update", hl.Swept))
	}
	if !hl.KeysLooked && !hl.Reachable {
		hl.Keys, hl.KeysLooked, hl.AnthropicEnv, hl.OarLogin = prev.Keys, prev.KeysLooked, prev.AnthropicEnv, prev.OarLogin // the last known
	}
	hl.Checked = now
	hl.Old = olderMaren(hl.Version, wantedVersion())
	f.Health = hl
	return f
}

// noteOnce remembers a deed unless it is the same as the last one (a
// friend that stays low on disk is not told about every half hour).
func noteOnce(f *hosts.Friend, now time.Time, text string) {
	if n := len(f.Deeds); n > 0 && f.Deeds[n-1].Text == text {
		return
	}
	f.Note(now, text)
}

// lookAtFriends looks at every friend at once and remembers it.
func lookAtFriends(hs map[string]*hosts.Host) map[string]*hosts.Friend {
	names := hosts.Names(hs)
	looks := make([]hosts.Health, len(names))
	var wg sync.WaitGroup
	for i, n := range names {
		wg.Add(1)
		go func(i int, h *hosts.Host) {
			defer wg.Done()
			looks[i] = probeFriend(h)
		}(i, hs[n])
	}
	wg.Wait()
	now := time.Now()
	c := hosts.LoadCare()
	for n := range c {
		if hs[n] == nil {
			delete(c, n) // forgotten friends are forgotten here too
		}
	}
	for i, n := range names {
		lookedAt(c, n, looks[i], now)
	}
	_ = hosts.SaveCare(c)
	return c
}

// catchUpFriend brings a friend that is behind to ver, built from maren's
// own source at the commit of ver (as the tide does). The caller holds the
// landing lock. Tests stand in for it.
var catchUpFriend = func(h *hosts.Host, ver string) error {
	repo, err := selfRepo()
	if err != nil {
		return errors.New(say("maren's source is not registered here"))
	}
	rev := versionRev(ver)
	if rev == "" {
		return fmt.Errorf("%s cannot be built again", ver)
	}
	dir := filepath.Join(tideDir(), "friend-build")
	clean := func() {
		if exists(dir) {
			_ = git.RemoveWorktree(repo.Root, dir, true)
			_ = os.RemoveAll(dir)
		}
		_, _ = git.Run(repo.Root, "worktree", "prune")
	}
	clean()
	defer clean()
	if _, err := git.Run(repo.Root, "rev-parse", "--verify", "-q", rev+"^{commit}"); err != nil {
		_, _ = git.Run(repo.Root, "fetch", "-q", "--tags", "origin")
	}
	if _, err := git.Run(repo.Root, "worktree", "add", "--detach", dir, rev); err != nil {
		return err
	}
	return updateFriend(h, dir, ver)
}

// updateFriend builds maren from dir for the friend's platform and copies it there.
func updateFriend(h *hosts.Host, dir, ver string) error {
	goBin, err := goTool()
	if err != nil {
		return err
	}
	goos, goarch, err := hostPlatform(h)
	if err != nil {
		return err
	}
	bin := filepath.Join(tideDir(), "maren-"+goos+"-"+goarch)
	defer os.Remove(bin)
	c := exec.Command(goBin, "build", "-ldflags", versionLDFlags(dir, ver), "-o", bin, ".")
	c.Dir = dir
	c.Env = append(os.Environ(), "GOOS="+goos, "GOARCH="+goarch, "CGO_ENABLED=0")
	if out, err := c.CombinedOutput(); err != nil {
		return fmt.Errorf("building for %s/%s failed: %v %s", goos, goarch, err, lastLinesOf(strings.TrimSpace(string(out)), 3))
	}
	return pushBinary(h, bin)
}

// careForFriends is the server's round: look at every friend, catch up the
// ones that are behind (e.g. one that was away when the tide came), and
// leave alone the ones low on disk or busy.
func careForFriends(log io.Writer) {
	hs, err := hosts.Load()
	if err != nil || len(hs) == 0 {
		return
	}
	start := time.Now()
	c := lookAtFriends(hs)
	want := wantedVersion()
	for _, n := range hosts.Names(hs) {
		h, f := hs[n], c[n]
		if !f.Reachable || f.Version == "" {
			continue
		}
		now := time.Now()
		if why := f.Burdened(); why != "" {
			if f.Old {
				noteOnce(f, now, "maren "+want+" waits: "+why)
			}
			fmt.Fprintf(log, "friend %s: no heavy work: %s\n", n, why)
			continue
		}
		if f.Old {
			if !catchUpOne(h, f, want, log) {
				continue
			}
		}
	}
	keepCare(hs, c, start)
}

// catchUpOne brings one friend up to want under the landing lock (one copy to
// a friend at a time, never next to a landing). Its version is looked at
// again first: a tide may have brought it a newer maren meanwhile, and a
// friend is never brought back. It reports whether the friend is current.
func catchUpOne(h *hosts.Host, f *hosts.Friend, want string, log io.Writer) bool {
	release, err := lockLanding()
	if err != nil {
		fmt.Fprintf(log, "friend %s: a landing runs; catching up waits\n", h.Name)
		return false
	}
	defer release()
	now := time.Now()
	if again := probeFriend(h); !again.Reachable || !olderMaren(again.Version, want) {
		if again.Reachable {
			f.Version, f.Old, f.Checked = again.Version, false, time.Now()
		}
		return again.Reachable
	}
	was := f.Version
	if err := catchUpFriend(h, want); err != nil {
		noteOnce(f, now, "could not bring maren "+want+": "+truncate(oneLineText(err.Error()), 120))
		fmt.Fprintf(log, "friend %s: catching up failed: %v\n", h.Name, err)
		return false
	}
	f.Version, f.Old, f.Checked = want, false, time.Now()
	f.Note(now, "caught up: maren "+want+" (it had "+was+")")
	fmt.Fprintf(log, "friend %s: has maren %s now\n", h.Name, want)
	return true
}

// keepCare saves what a round (that took a while) learned, without losing
// what others wrote meanwhile (a tide's update, a look by 'maren friend'):
// the newer look wins, and the round's deeds since start are added.
func keepCare(hs map[string]*hosts.Host, c map[string]*hosts.Friend, start time.Time) {
	hosts.UpdateCare(func(all map[string]*hosts.Friend) {
		for n, f := range c {
			if hs[n] == nil {
				continue
			}
			cur := all[n]
			if cur == nil {
				all[n] = f
				continue
			}
			if !cur.Checked.After(f.Checked) {
				cur.Health = f.Health
			}
			// by time and text: a coarse clock (Windows) gives two deeds
			// one instant, and both are known
			type deedKey struct {
				at   int64
				text string
			}
			have := map[deedKey]bool{}
			for _, d := range cur.Deeds {
				have[deedKey{d.At.UnixNano(), d.Text}] = true
			}
			for _, d := range f.Deeds {
				if !d.At.Before(start) && !have[deedKey{d.At.UnixNano(), d.Text}] {
					cur.Note(d.At, d.Text)
					have[deedKey{d.At.UnixNano(), d.Text}] = true
				}
			}
		}
	})
}

// heavyVerbs start work that fills a disk and keeps CPUs busy.
var heavyVerbs = map[string]bool{"spawn": true, "auto-run": true}

// friendGuard says why heavy work must not go to a friend now ("" when it
// may), from the last look (a fresh one: within two hours).
func friendGuard(name string, args []string) string {
	if len(args) == 0 || !heavyVerbs[args[0]] {
		return ""
	}
	f := hosts.LoadCare()[name]
	if f == nil || !f.Reachable || time.Since(f.Checked) > 2*time.Hour {
		return ""
	}
	if f.LowOnDisk() {
		return fmt.Sprintf(sayFormat("%s is low on disk (%s free); maren starts no heavy work there. Free some space, then 'maren friend' looks again"), name, hosts.GB(f.DiskFree))
	}
	return ""
}

// showFriends looks at every friend and shows how each is, and what maren
// did for them lately.
func showFriends() error {
	hs, err := hosts.Load()
	if err != nil {
		return err
	}
	if len(hs) == 0 {
		info("no friends yet. A friend is open water next to our sea; add one with:\n  maren friend add wsl --wsl Ubuntu   or   maren friend add box --ssh user@host")
		return nil
	}
	c := lookAtFriends(hs)
	now := time.Now()
	want := wantedVersion()
	for _, n := range hosts.Names(hs) {
		if c[n].Offline {
			info("this machine is offline: the friends could not be looked at")
			break
		}
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "FRIEND\tWHERE\tHOW\tMAREN")
	for _, n := range hosts.Names(hs) {
		f := c[n]
		how := howOf(f.Health, now, false) // the ways follow on lines of their own
		if hs[n].Unsafe {
			how += " · unsafe: no islands placed"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", n, friendWhere(hs[n], f.Health), how, friendMaren(f.Health, want))
		for _, l := range friendWays(hs[n], f.Health) {
			fmt.Fprint(w, l)
		}
		if f.KeysLooked {
			for _, l := range keyLines(neededKeys(n), f.Keys, f.AnthropicEnv || f.OarLogin) {
				fmt.Fprintf(w, "\t\t%s (there)\t\t\n", l)
			}
		}
	}
	_ = w.Flush()
	for _, l := range keyLines(neededKeys(""), keyring.Names(), oarOtherwise()) {
		info("this machine: %s", l)
	}
	if deeds := hosts.RecentDeeds(c, now.Add(-7*24*time.Hour)); len(deeds) > 0 {
		fmt.Println("\nLately:")
		for k, d := range deeds {
			if k == 10 {
				break
			}
			fmt.Printf("  %s  %s\n", d.At.Format("Jan 2 15:04"), d.Text)
		}
	}
	return nil
}

// friendWhere is how a friend is reached: for one with several addresses,
// the way in use, e.g. "ssh via tailscale" (its ways follow, see friendWays).
func friendWhere(h *hosts.Host, f hosts.Health) string {
	addrs := h.Addresses()
	if h.Type != "ssh" || len(addrs) < 2 {
		return h.Describe()
	}
	if !f.Reachable || f.Via == "" {
		return fmt.Sprintf("ssh, %d ways", len(addrs))
	}
	if indexOf(addrs, f.Via) < 0 { // it answered on an address removed since
		return h.Describe()
	}
	label := ""
	if ws := currentWays(h, f); ws != nil {
		label = hosts.WayLabels(ws)[indexOf(addrs, f.Via)]
	} else if label = hosts.NetworkOf(f.Via); label == "" {
		label = f.Via
	}
	return "ssh via " + label
}

// currentWays are the ways of the last look, when they are of the
// friend's addresses now (nil when the addresses changed since).
func currentWays(h *hosts.Host, f hosts.Health) []hosts.Way {
	addrs := h.Addresses()
	if len(f.Ways) != len(addrs) {
		return nil
	}
	for i, w := range f.Ways {
		if w.Addr != addrs[i] {
			return nil
		}
	}
	return f.Ways
}

// friendWays are the table rows under a friend with several addresses, one
// per way: its state (the one in use marked ▸) and its address.
func friendWays(h *hosts.Host, f hosts.Health) []string {
	ws := currentWays(h, f)
	if len(ws) < 2 || f.Offline {
		return nil
	}
	labels := hosts.WayLabels(ws)
	var out []string
	for i, w := range ws {
		mark := "  "
		if f.Reachable && w.Addr == f.Via {
			mark = "▸ "
		}
		out = append(out, fmt.Sprintf("\t%s%s %s\t%s\t\t\n", mark, labels[i], w.State(), w.Addr))
	}
	return out
}

// friendHow is how a friend is, short, with the way it is reached when it
// has several, e.g. "well via tailscale (LAN ✗ timeout) · 40.0 GB free".
func friendHow(f hosts.Health, now time.Time) string { return howOf(f, now, true) }

func howOf(f hosts.Health, now time.Time, withVia bool) string {
	if f.Offline {
		s := "not looked at: this machine is offline"
		if !f.LastSeen.IsZero() {
			s += " (last seen " + hosts.Ago(now, f.LastSeen) + ")"
		}
		return s
	}
	if !f.Reachable {
		s := "silent"
		if !f.LastSeen.IsZero() {
			s += ", last seen " + hosts.Ago(now, f.LastSeen)
		}
		if f.Problem != "" {
			s += ": " + truncate(f.Problem, 80)
		}
		return s
	}
	first := howWord(f)
	if withVia {
		first += viaSummary(f)
	}
	parts := []string{first}
	if f.DiskFree > 0 {
		parts = append(parts, hosts.GB(f.DiskFree)+" free")
	}
	if f.CPUs > 0 {
		parts = append(parts, fmt.Sprintf("load %.1f/%d", f.Load, f.CPUs))
	}
	return strings.Join(parts, " · ")
}

func howWord(f hosts.Health) string {
	switch {
	case f.LowOnDisk():
		return "low on disk"
	case f.Busy():
		return "busy"
	}
	return "well"
}

// viaSummary is the way a friend with several is reached, and the ways
// that failed: " via tailscale (LAN ✗ timeout)" ("" with one way).
func viaSummary(f hosts.Health) string {
	if len(f.Ways) < 2 || f.Via == "" {
		return ""
	}
	labels := hosts.WayLabels(f.Ways)
	via := ""
	var bad []string
	for i, w := range f.Ways {
		switch {
		case w.Addr == f.Via:
			via = labels[i]
		case !w.OK:
			bad = append(bad, labels[i]+" "+w.State())
		}
	}
	if via == "" {
		return ""
	}
	s := " via " + via
	if len(bad) > 0 {
		s += " (" + strings.Join(bad, ", ") + ")"
	}
	return s
}

func friendMaren(f hosts.Health, want string) string {
	switch {
	case f.Version == "":
		if f.Reachable {
			return "not installed"
		}
		return "?"
	case f.Old:
		return f.Version + " (older than " + want + ")"
	case f.Version == want:
		return f.Version + " (current)"
	}
	return f.Version
}

var friendCareCmd = &cobra.Command{
	Use:   "care",
	Short: "Look after the friends now: how they are, catch up the ones behind, wash their landed sessions",
	Long: `What the harbor runs every half hour ([every] in vessel.toml): look at each friend (is it there,
which maren, disk, load), bring the ones that are behind the maren they should run
(built from maren's own source, as the tide does), wash away their sessions
whose PR has merged. A friend
that is low on disk or busy is left alone.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		careForFriends(os.Stdout)
		return nil
	},
}

func init() { hostCmd.AddCommand(friendCareCmd) }

// friendFlag lets --friend stand for --host everywhere.
func friendFlag(_ *pflag.FlagSet, n string) pflag.NormalizedName {
	if n == "friend" {
		n = "host"
	}
	return pflag.NormalizedName(n)
}
