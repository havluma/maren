package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"github.com/havluma/maren/internal/config"
	"github.com/havluma/maren/internal/git"
	"github.com/havluma/maren/internal/name"
	"github.com/spf13/cobra"
)

// The tide: maren changes itself without you stopping anything. A new maren
// is built from source and tested ("prepared"); the running console
// applies it at a quiet moment: swaps the binary (a running .exe can be
// renamed, not overwritten), restarts the server and itself, and says
// what changed. If the new maren does not start, the old one comes back.

func tideDir() string { return filepath.Join(config.Home(), "tide") }

func exeName(base string) string {
	if runtime.GOOS == "windows" {
		return base + ".exe"
	}
	return base
}

func tideNext() string   { return filepath.Join(tideDir(), exeName("maren-next")) }
func tideReady() string  { return filepath.Join(tideDir(), "ready") }
func tideChange() string { return filepath.Join(tideDir(), "changed") }

// selfRepo is maren's own source, the repo registered as maren.
func selfRepo() (*config.Repo, error) { return config.RepoByName(name.Binary) }

// tideSource is where maren's source is: --source, or the registered repo
// named "maren".
func tideSource(flag string) (string, error) {
	if flag != "" {
		return filepath.Abs(config.ExpandHome(flag))
	}
	if r, err := selfRepo(); err == nil {
		return r.Root, nil
	}
	return "", errors.New(say("where is maren's source? give --source <folder> (or register it: maren repo add <folder>)"))
}

// versionLDFlags is the -ldflags that stamps ver into the maren built from
// source. The package path comes from the source's go.mod, not from this
// binary: when the module moves (github.com/havluma/maren -> .../maren), the
// running maren must still stamp the new build, or its --version check fails
// and the tide never lands.
func versionLDFlags(source, ver string) string {
	return "-X " + sourceModule(source) + "/cmd.version=" + ver
}

// sourceModule reads the module path from source/go.mod. Without one it
// falls back to this binary's own module.
func sourceModule(source string) string {
	if b, err := os.ReadFile(filepath.Join(source, "go.mod")); err == nil {
		for _, line := range strings.Split(string(b), "\n") {
			f := strings.Fields(line)
			if len(f) >= 2 && f[0] == "module" {
				if m := strings.Trim(f[1], `"`); m != "" && m != "(" {
					return m
				}
			}
		}
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Path != "" {
		return bi.Main.Path
	}
	return "github.com/havluma/maren"
}

// goTool finds go.
func goTool() (string, error) {
	if p, err := exec.LookPath("go"); err == nil {
		return p, nil
	}
	for _, p := range []string{`C:\Program Files\Go\bin\go.exe`, "/usr/local/go/bin/go", "/usr/lib/go/bin/go"} {
		if exists(p) {
			return p, nil
		}
	}
	return "", errors.New(say("the tide needs Go to build maren (https://go.dev/dl)"))
}

// prepareTide builds and tests a new maren from source. It returns its version.
func prepareTide(source string) (string, error) {
	goBin, err := goTool()
	if err != nil {
		return "", err
	}
	ver, _ := git.Run(source, "describe", "--tags", "--always", "--dirty")
	ver = strings.TrimSpace(ver)
	if ver == "" {
		ver = "dev"
	}
	// never backwards (#182): refused before anything is built
	head, _ := git.Run(source, "rev-parse", "HEAD")
	if inst := installedVersion(); olderThanInstalled(source, head, inst) {
		return "", refuseOlder(ver, inst)
	}
	if err := os.MkdirAll(tideDir(), 0o755); err != nil {
		return "", err
	}
	tmp := tideNext() + ".tmp"
	c := exec.Command(goBin, "build", "-ldflags", versionLDFlags(source, ver), "-o", tmp, ".")
	c.Dir = source
	c.Env = append(os.Environ(), "GOTOOLCHAIN=auto") // a newer toolchain line is fetched (#128)
	if out, err := c.CombinedOutput(); err != nil {
		return "", errorf("building maren %s failed:\n%s", ver, strings.TrimSpace(string(out)))
	}
	if out, err := exec.Command(tmp, "--version").Output(); err != nil || !strings.Contains(string(out), ver) {
		_ = os.Remove(tmp)
		return "", errorf("the new maren does not start (%v)", err)
	}
	_ = os.Remove(tideNext())
	if err := os.Rename(tmp, tideNext()); err != nil {
		return "", err
	}
	// the oar the new maren is built with, when another (or none) is installed:
	// without it the tide is not ready (the harbor's turns need it)
	if err := prepareOar(goBin, source, tideNext()); err != nil {
		return "", err
	}
	from := strings.TrimPrefix(version, "v")
	changes := ""
	if log, err := git.Run(source, "log", "--format=- %s", "-n", "8", "v"+from+"..HEAD"); err == nil {
		changes = log
	}
	note := fmt.Sprintf("%s\n%s\n%s\n", ver, version, changes)
	return ver, os.WriteFile(tideReady(), []byte(note), 0o644)
}

// readyTide returns the version waiting to be applied ("" if none).
func readyTide() string {
	b, err := os.ReadFile(tideReady())
	if err != nil || !exists(tideNext()) {
		return ""
	}
	v, _, _ := strings.Cut(string(b), "\n")
	return strings.TrimSpace(v)
}

// applyTide swaps the running maren for the prepared one and stops the
// server (it starts again, new, when needed). The old binary is kept as
// <maren>.old for --rollback. Only one console lands a tide: it holds the
// landing lock (two consoles both swapping broke maren.exe, 3 Dec).
func applyTide() error {
	release, err := lockLanding()
	if err != nil {
		return errorf("another console lands the tide: %w", err)
	}
	defer release()
	ver := readyTide()
	if ver == "" {
		return errors.New(say("no new maren prepared (maren tide)"))
	}
	if err := refuseStagedOlder(ver); err != nil {
		return err
	}
	cur, err := runningExe()
	if err != nil {
		return err
	}
	if why := oarBlocksSwap(cur, tideNext()); why != "" {
		return errors.New(say(why))
	}
	if err := swapIn(cur, tideNext()); err != nil {
		return err
	}
	if err := installOar(cur); err != nil {
		if rerr := rollbackAt(cur); rerr != nil {
			return errorf("%w (and the old maren could not be put back: %v)", err, rerr)
		}
		return errorf("%w; the old maren is back", err)
	}
	note, _ := os.ReadFile(tideReady())
	_ = os.WriteFile(tideChange(), note, 0o644)
	_ = os.Remove(tideReady())
	return nil
}

// swapIn puts next where cur is, keeping cur as cur.old; on any failure
// the old binary is put back.
func swapIn(cur, next string) error {
	// Each previous maren gets its own name: an earlier one may still run
	// (a console that restarted waits on it) and cannot be replaced.
	cleanOldBinaries(cur)
	old := name.Aside(cur)
	if err := os.Rename(cur, old); err != nil {
		return errorf("could not move the running maren aside: %w", err)
	}
	if err := copyExe(next, cur); err != nil {
		if rerr := os.Rename(old, cur); rerr != nil {
			return errorf("could not put the new maren in place: %w; the old maren could NOT be put back: %v", err, rerr)
		}
		return errorf("could not put the new maren in place: %w", err)
	}
	if err := startsUpCheck(cur); err != nil {
		if rerr := putBack(old, cur); rerr != nil {
			return errorf("the new maren did not start (%v); the old maren could NOT be put back: %v", err, rerr)
		}
		return errorf("the new maren did not start (%v); the old one is back", err)
	}
	_ = os.WriteFile(filepath.Join(tideDir(), "previous"), []byte(old), 0o644)
	return nil
}

// putBack removes the new maren at cur and moves old back there.
func putBack(old, cur string) error {
	if err := os.Remove(cur); err != nil && !os.IsNotExist(err) {
		return err
	}
	return os.Rename(old, cur)
}

// startsUpCheck is startsUp; a test replaces it.
var startsUpCheck = startsUp

// startsUp checks that the maren at exe runs (maren --version). A program
// just written may be held for a moment (on Windows a virus scanner opens
// it), so it gets a few tries before it counts as broken. One that hangs
// counts as broken too.
func startsUp(exe string) error {
	var err error
	for try := 0; try < 4; try++ {
		if try > 0 {
			time.Sleep(time.Duration(try) * startsUpPause)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		var out []byte
		out, err = exec.CommandContext(ctx, exe, "--version").Output()
		cancel()
		if err == nil {
			if len(out) > 0 {
				return nil
			}
			err = errors.New("it printed no version")
		}
	}
	return err
}

// startsUpPause is the first wait between two tries of startsUp.
var startsUpPause = time.Second

// cleanOldBinaries removes previous marens that no longer run (the newest is
// kept for rollback; one still running cannot be removed and stays).
func cleanOldBinaries(cur string) {
	olds, _ := filepath.Glob(cur + ".old*")
	if len(olds) <= 1 {
		return
	}
	newest := ""
	var newestT time.Time
	for _, o := range olds {
		if st, err := os.Stat(o); err == nil && st.ModTime().After(newestT) {
			newest, newestT = o, st.ModTime()
		}
	}
	for _, o := range olds {
		if o != newest {
			_ = os.Remove(o)
		}
	}
}

func copyExe(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// runningExe is this binary's path, links resolved.
func runningExe() (string, error) {
	cur, err := os.Executable()
	if err != nil {
		return "", err
	}
	if r, err := filepath.EvalSymlinks(cur); err == nil {
		cur = r
	}
	return cur, nil
}

// rollbackTide brings the previous binary back, to the name it was taken
// from.
func rollbackTide() error {
	cur, err := runningExe()
	if err != nil {
		return err
	}
	return rollbackAt(cur)
}

// rollbackAt is rollbackTide for the binary running at cur.
func rollbackAt(cur string) error {
	old := ""
	if b, err := os.ReadFile(filepath.Join(tideDir(), "previous")); err == nil {
		old = strings.TrimSpace(string(b))
	}
	if old == "" || !exists(old) {
		old = cur + ".old"
	}
	if !exists(old) {
		return errors.New(say("there is no previous maren to go back to"))
	}
	dest := takenFrom(old)
	if samePathFold(dest, old) || !samePathFold(filepath.Dir(dest), filepath.Dir(cur)) {
		// kept by an install elsewhere (or under a name we cannot read):
		// it comes back where this one runs
		dest = cur
	}
	back := dest + ".rolledback"
	_ = os.Remove(back)
	if err := os.Rename(dest, back); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(old, dest); err != nil {
		_ = os.Rename(back, dest)
		return err
	}
	return nil
}

// takenFrom is the path a previous binary was moved aside from:
// maren.exe.old-20260101-120000 (or maren.exe.old) was maren.exe.
func takenFrom(old string) string {
	dir, base := filepath.Dir(old), filepath.Base(old)
	if i := strings.LastIndex(base, ".old"); i > 0 {
		return filepath.Join(dir, base[:i])
	}
	return old
}

func samePathFold(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

var tideOpts struct {
	source        string
	now, rollback bool
	trim          bool
}

var tideCmd = &cobra.Command{
	Use:   "tide",
	Short: "Change maren without stopping: build the new one from source; the console swaps at a quiet moment",
	Long: `The tide brings a new maren in without you stopping anything:

  maren tide              build and test the new maren from source (the "maren" repo, or
                         --source); the running console swaps to it at a quiet moment
                         (no agent working, nobody typing), restarts the server and itself,
                         and says what changed; it fetches origin first and builds
                         origin/main when the checkout is behind it or on another
                         branch, and never brings in a maren older than the installed one
  maren tide --now        build and swap right away (use it when no console runs)
  maren tide --rollback   bring the previous maren back
  maren tide --trim       the server's daily trim, once now: archived runs older than a
                         day, ended deckhands' folders (no run/live.lock, an hour still),
                         the Go build cache when over 3 GB

Conversations are kept on disk: sessions resume when you open them again.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if tideOpts.trim {
			return trimNow()
		}
		if tideOpts.rollback {
			if err := rollbackTide(); err != nil {
				return err
			}
			info("the previous maren is back (restart the console to use it)")
			return nil
		}
		src, err := tideSource(tideOpts.source)
		if err != nil {
			return err
		}
		dir := src
		if tideOpts.source == "" {
			// maren's main checkout may be behind origin: build what is on origin (#182)
			d, note, done, err := tideBuildDir(src)
			if err != nil {
				return err
			}
			defer done()
			if note != "" {
				info("%s", note)
			}
			dir = d
		}
		info("building maren from %s ...", dir)
		ver, err := prepareTide(dir)
		if err != nil {
			return err
		}
		if !tideOpts.now {
			info("maren %s is ready; the console changes to it at a quiet moment (or: maren tide --now)", ver)
			return nil
		}
		if err := applyTide(); err != nil {
			return err
		}
		info("maren is now %s", ver)
		return nil
	},
}

func init() {
	tideCmd.Flags().StringVar(&tideOpts.source, "source", "", "maren's source folder (default: the repo registered as maren)")
	tideCmd.Flags().BoolVar(&tideOpts.now, "now", false, "swap right away")
	tideCmd.Flags().BoolVar(&tideOpts.rollback, "rollback", false, "bring the previous maren back")
	tideCmd.Flags().BoolVar(&tideOpts.trim, "trim", false, "the server's daily trim, once now: old archived runs, ended deckhands' folders, the Go build cache over 3 GB")
	rootCmd.AddCommand(tideCmd)
}
