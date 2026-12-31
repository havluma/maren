package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/havluma/maren/internal/git"
	"github.com/havluma/maren/internal/name"
	"github.com/havluma/maren/internal/proc"
)

// The tide only goes forward (#182): it builds from what is on origin, not
// from a checkout that fell behind, and it never stages or swaps in a maren
// whose commit is older than the installed one. (maren tide --rollback is
// the one way back, asked for on purpose.)

// tideBuildDir is where the tide builds maren from, given maren's main
// checkout: the checkout itself when it is on origin's default branch and
// has all of it; otherwise a clean worktree of origin/<main> in maren's own
// folder, so the checkout is left as it is. done removes that worktree.
// Without an origin the checkout is built as it is.
func tideBuildDir(root string) (dir, note string, done func(), err error) {
	done = func() {}
	main, start, fetchNote, ok := git.OriginDefault(root) // fetches origin's main
	if !ok {
		return root, "", done, nil
	}
	note = fetchNote
	if cur, _ := git.CurrentBranch(root); cur == main {
		if _, err := git.Run(root, "merge-base", "--is-ancestor", start, "HEAD"); err == nil {
			return root, note, done, nil
		}
		note = joinNote(note, "the checkout's "+main+" is behind "+start+": building "+start)
	} else {
		note = joinNote(note, "the checkout is on "+firstNonEmpty(cur, "a detached HEAD")+", not "+main+": building "+start)
	}
	// one folder per tide process: two tides at once (one by hand, one the
	// server's) must not remove each other's worktree
	removeBuild := func(d string) {
		if exists(d) {
			_ = git.RemoveWorktree(root, d, true)
			_ = os.RemoveAll(d)
		}
	}
	olds, _ := filepath.Glob(filepath.Join(tideDir(), "build-*"))
	for _, o := range olds { // left by a tide that died
		if pid, err := strconv.Atoi(strings.TrimPrefix(filepath.Base(o), "build-")); err == nil && !proc.Alive(pid) {
			removeBuild(o)
		}
	}
	dir = filepath.Join(tideDir(), "build-"+strconv.Itoa(os.Getpid()))
	clean := func() {
		removeBuild(dir)
		_, _ = git.Run(root, "worktree", "prune")
	}
	clean()
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return "", note, done, err
	}
	if _, err := git.Run(root, "worktree", "add", "--detach", dir, start); err != nil {
		clean()
		return "", note, done, err
	}
	return dir, note, clean, nil
}

func joinNote(a, b string) string {
	if a == "" {
		return b
	}
	return a + "; " + b
}

// describedCommit is the commit a version names, as git can resolve it:
// v0.25.3-150-gabc1234[-dirty] → abc1234, dev-abc1234 → abc1234, abc1234
// (describe --always, no tags) → abc1234, v0.25.3 → the tag. "" when the
// version names no commit (dev).
func describedCommit(ver string) string {
	ver = strings.TrimSuffix(strings.TrimSpace(ver), "-dirty")
	if m := describedRe.FindStringSubmatch(ver); m != nil {
		return m[1]
	}
	if m := devRe.FindStringSubmatch(ver); m != nil {
		return m[1]
	}
	if hashRe.MatchString(ver) {
		return ver
	}
	if tagRe.MatchString(ver) {
		return ver
	}
	return ""
}

var (
	describedRe = regexp.MustCompile(`-g([0-9a-f]{7,40})$`)
	devRe       = regexp.MustCompile(`^dev-([0-9a-f]{7,40})$`)
	hashRe      = regexp.MustCompile(`^[0-9a-f]{7,40}$`)
	tagRe       = regexp.MustCompile(`^v\d+(\.\d+)*$`)
)

// olderThanInstalled says whether commit (a revision in repo dir) is older
// than the installed maren: a different commit that the installed one already
// has. When the installed commit is not known in dir, it cannot tell (false).
func olderThanInstalled(dir, commit, installed string) bool {
	inst := describedCommit(installed)
	if inst == "" || commit == "" {
		return false
	}
	resolve := func(rev string) string {
		out, err := git.Run(dir, "rev-parse", "--verify", "-q", rev+"^{commit}")
		if err != nil {
			return ""
		}
		return strings.TrimSpace(out)
	}
	b, i := resolve(commit), resolve(inst)
	if b == "" || i == "" || b == i {
		return false
	}
	_, err := git.Run(dir, "merge-base", "--is-ancestor", b, i)
	return err == nil
}

// installedVersion is the version of the installed maren: the binary that
// runs (asked, as it may have been swapped under this process), else this
// process's own. A var so tests can stand in for it.
var installedVersion = func() string {
	exe, err := runningExe()
	if err == nil {
		base := strings.TrimSuffix(strings.ToLower(filepath.Base(exe)), ".exe")
		if base == name.Binary {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if out, err := exec.CommandContext(ctx, exe, "--version").Output(); err == nil {
				if f := strings.Fields(string(out)); len(f) > 0 {
					return f[len(f)-1]
				}
			}
		}
	}
	return version
}

// refuseStagedOlder is the last look before a swap: a staged maren that is
// older than the installed one (staged before a newer one came in) is
// thrown away, not swapped in. It needs maren's source to tell; without it
// the swap goes on as before.
func refuseStagedOlder(ver string) error {
	repo, err := selfRepo()
	if err != nil {
		return nil
	}
	installed := installedVersion()
	if !olderThanInstalled(repo.Root, describedCommit(ver), installed) {
		return nil
	}
	_ = os.Remove(tideReady())
	_ = os.Remove(tideNext())
	return refuseOlder(ver, installed)
}

// refuseOlder is the tide line and the error for a build older than the
// installed maren.
func refuseOlder(ver, installed string) error {
	text := fmt.Sprintf(sayFormat("did not bring in maren %s: it is older than the installed %s (the tide only goes forward)"), ver, installed)
	tideEvent("error", text)
	return errors.New(text)
}
