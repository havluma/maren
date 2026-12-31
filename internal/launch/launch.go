// Package launch runs programs inline or in new terminal tabs.
package launch

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/havluma/maren/internal/name"
)

// Env builds an environment from the current process plus extra values.
func Env(extra map[string]string) []string {
	env := os.Environ()
	for k, v := range extra {
		env = append(env, k+"="+v)
	}
	return env
}

// Detect resolves "auto" to a concrete launcher name.
func Detect(pref string) string {
	if pref != "" && pref != "auto" {
		return pref
	}
	if os.Getenv("TMUX") != "" {
		return "tmux"
	}
	if runtime.GOOS == "windows" {
		if _, err := exec.LookPath("wt"); err == nil {
			return "wt"
		}
	}
	if _, err := exec.LookPath("tmux"); err == nil {
		return "tmux"
	}
	return "inline"
}

type tmuxSess struct {
	name   string
	exists bool
}

// tmuxSession picks the tmux session tabs open in: the one named after the
// program (maren), else a new one.
func tmuxSession(has func(string) bool) tmuxSess {
	for _, n := range []string{name.Binary} {
		if has(n) {
			return tmuxSess{n, true}
		}
	}
	return tmuxSess{name.Binary, false}
}

// tmuxArgs opens argv as a window in sess, or starts sess (detached) with it.
func tmuxArgs(sess tmuxSess, title, dir string, argv []string) []string {
	var args []string
	if sess.exists {
		args = []string{"new-window", "-t", "=" + sess.name + ":", "-n", title, "-c", dir, "--"}
	} else {
		args = []string{"new-session", "-d", "-s", sess.name, "-n", title, "-c", dir, "--"}
	}
	return append(args, argv...)
}

// Tab opens argv in a new terminal tab titled title, in dir.
// It returns a hint to show the user, if any.
func Tab(launcher, title, dir string, argv []string) (string, error) {
	switch launcher {
	case "wt":
		args := []string{"-w", "0", "new-tab", "-d", dir, "--title", title, "--"}
		for _, a := range argv {
			// ';' separates wt sub-commands; escape it.
			args = append(args, strings.ReplaceAll(a, ";", `\;`))
		}
		return "", exec.Command("wt", args...).Start()
	case "tmux":
		if os.Getenv("TMUX") != "" {
			args := append([]string{"new-window", "-n", title, "-c", dir, "--"}, argv...)
			return "", exec.Command("tmux", args...).Run()
		}
		// "=" matches the name exactly, so maren never lands in maren-dev.
		sess := tmuxSession(func(s string) bool { return exec.Command("tmux", "has-session", "-t", "="+s).Run() == nil })
		args := tmuxArgs(sess, title, dir, argv)
		if err := exec.Command("tmux", args...).Run(); err != nil {
			return "", err
		}
		return fmt.Sprintf("opened in tmux session '%s' (tmux attach -t %s)", sess.name, sess.name), nil
	default:
		return "", fmt.Errorf("launcher %q cannot open tabs; use wt (Windows Terminal) or tmux, or attach without --tab", launcher)
	}
}
