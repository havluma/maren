// Package git wraps the git command line.
package git

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"time"
)

// Run executes git in dir and returns trimmed stdout.
func Run(dir string, args ...string) (string, error) {
	// A hung git (a lock, a slow disk) must not pile up: it is stopped.
	ctx, cancel := context.WithTimeout(context.Background(), runTimeout)
	defer cancel()
	cmd := Command(ctx, args...)
	cmd.Dir = dir
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), msg)
	}
	return strings.TrimRight(out.String(), " \r\n\t"), nil
}

// CurrentBranch returns the checked-out branch (or a short commit if detached).
func CurrentBranch(dir string) (string, error) {
	b, err := Run(dir, "rev-parse", "--abbrev-ref", "HEAD")
	if err == nil && b != "HEAD" {
		return b, nil
	}
	return Run(dir, "rev-parse", "--short", "HEAD")
}

// OriginDefault is the default branch of origin (main, master, or what
// origin's HEAD points to), fetched now so new work starts from what is on
// origin rather than from whatever the main checkout has locally (#169).
// start is the ref to branch from ("origin/main"). A fetch that fails (no
// network) leaves the last fetched ref and says so in note; ok is false
// when the repo has no origin or origin has no such branch fetched.
func OriginDefault(root string) (name, start, note string, ok bool) {
	if _, err := Run(root, "remote", "get-url", "origin"); err != nil {
		return "", "", "", false
	}
	known := func() string {
		if head, err := Run(root, "symbolic-ref", "-q", "--short", "refs/remotes/origin/HEAD"); err == nil {
			if n := strings.TrimPrefix(strings.TrimSpace(head), "origin/"); n != "" && n != head {
				return n
			}
		}
		for _, n := range []string{"main", "master"} {
			if _, err := Run(root, "rev-parse", "--verify", "-q", "refs/remotes/origin/"+n); err == nil {
				return n
			}
		}
		return ""
	}
	name = known()
	if name == "" { // never fetched, or origin's HEAD not known yet: ask origin
		_, _ = Run(root, "remote", "set-head", "origin", "--auto")
		_, _ = Run(root, "fetch", "-q", "origin")
		if name = known(); name == "" {
			return "", "", "", false
		}
	}
	if _, err := Run(root, "fetch", "-q", "origin", "+refs/heads/"+name+":refs/remotes/origin/"+name); err != nil { // + as git's own refspec: only the local copy of origin's branch
		note = "could not fetch origin/" + name + " (" + err.Error() + "); starting from the last fetched one"
	}
	if _, err := Run(root, "rev-parse", "--verify", "-q", "refs/remotes/origin/"+name); err != nil {
		return "", "", "", false
	}
	return name, "origin/" + name, note, true
}

// RemoveWorktree removes a worktree.
func RemoveWorktree(root, path string, force bool) error {
	args := []string{"worktree", "remove", path}
	if force {
		args = append(args, "--force")
	}
	_, err := Run(root, args...)
	return err
}

// runTimeout is the longest a git call may take (fetch/push/clone run
// through their own commands, not Run).
var runTimeout = 10 * time.Minute
