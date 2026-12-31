package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/havluma/maren/internal/testmain"

	"github.com/havluma/maren/internal/config"
	"github.com/havluma/maren/internal/name"
)

// installed makes the installed maren the given version for a test.
func installed(t *testing.T, ver string) {
	was := installedVersion
	installedVersion = func() string { return ver }
	t.Cleanup(func() { installedVersion = was })
}

// commitAndPush adds a commit on the checkout's main and pushes it; it
// returns the commit.
func commitAndPush(t *testing.T, root, text string) string {
	t.Helper()
	write(t, root+"/a.txt", text+"\n")
	mustGit(t, root, "commit", "-q", "-am", text)
	mustGit(t, root, "push", "-q", "origin", "main")
	return mustGit(t, root, "rev-parse", "HEAD")
}

// A main checkout behind origin/main (the 04:25 tide of #182) is not built:
// origin/main is, in a worktree of maren's own, and the checkout is left as
// it was.
func TestTideBuildsOriginMainWhenTheCheckoutIsBehind(t *testing.T) {
	testmain.E2E(t, "slow: many real git processes")
	_, root := tideRepo(t)
	old := mustGit(t, root, "rev-parse", "HEAD")
	newest := commitAndPush(t, root, "two")
	mustGit(t, root, "reset", "-q", "--hard", old)                  // behind origin/main
	mustGit(t, root, "update-ref", "refs/remotes/origin/main", old) // not fetched yet
	stale := filepath.Join(tideDir(), "build-99999999")             // left by a tide that died
	if err := os.MkdirAll(stale, 0o755); err != nil {
		t.Fatal(err)
	}

	dir, note, done, err := tideBuildDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if samePathFold(dir, root) {
		t.Fatalf("built the checkout that is behind (note %q)", note)
	}
	if got := mustGit(t, dir, "rev-parse", "HEAD"); got != newest {
		t.Errorf("builds %s, want origin/main %s", got, newest)
	}
	if !strings.Contains(note, "behind origin/main") {
		t.Errorf("note %q does not say why", note)
	}
	if got := mustGit(t, root, "rev-parse", "HEAD"); got != old {
		t.Errorf("the checkout was moved to %s", got)
	}
	done()
	if exists(dir) {
		t.Errorf("the build worktree %s stays", dir)
	}
	if exists(stale) {
		t.Errorf("the stale build folder %s stays", stale)
	}

	// on another branch: origin/main too
	mustGit(t, root, "checkout", "-q", "-b", "other")
	dir, note, done, err = tideBuildDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := mustGit(t, dir, "rev-parse", "HEAD"); samePathFold(dir, root) || got != newest {
		t.Errorf("on a branch: builds %s in %s (note %q)", got, dir, note)
	}
	done()

	// up to date (or ahead): the checkout itself
	mustGit(t, root, "checkout", "-q", "main")
	mustGit(t, root, "merge", "-q", "--ff-only", "origin/main")
	write(t, root+"/a.txt", "ahead\n")
	mustGit(t, root, "commit", "-q", "-am", "ahead")
	dir, _, done, err = tideBuildDir(root)
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	if !samePathFold(dir, root) {
		t.Errorf("a checkout with all of origin/main builds in %s, want %s", dir, root)
	}
}

// A build whose commit the installed maren already has is refused before it
// is built, and the tide line says so.
func TestTideRefusesAnOlderBuild(t *testing.T) {
	_, root := tideRepo(t)
	old := mustGit(t, root, "rev-parse", "HEAD")
	newest := commitAndPush(t, root, "two")
	installed(t, "v0.25.3-150-g"+newest[:7])
	mustGit(t, root, "reset", "-q", "--hard", old)

	_, err := prepareTide(root)
	if err == nil || !strings.Contains(err.Error(), "older than the installed v0.25.3-150-g"+newest[:7]) {
		t.Fatalf("an older build: %v, want refused", err)
	}
	if exists(tideNext()) || exists(tideReady()) {
		t.Error("the older build was staged")
	}
	if ev := tideEventTexts(); !strings.Contains(ev, "error: did not bring in "+name.Binary) || !strings.Contains(ev, "only goes forward") {
		t.Errorf("tide line:\n%s", ev)
	}
}

// What counts as older: only a different commit the installed one has.
func TestOlderThanInstalled(t *testing.T) {
	_, root := tideRepo(t)
	old := mustGit(t, root, "rev-parse", "HEAD")
	newest := commitAndPush(t, root, "two")
	mustGit(t, root, "tag", "v1.0.0", newest)
	for _, c := range []struct {
		build, installed string
		want             bool
	}{
		{old, "v0.25.3-150-g" + newest[:7], true},
		{old, "v0.25.3-150-g" + newest[:7] + "-dirty", true},
		{old, "dev-" + newest[:7], true},
		{old, "v1.0.0", true},
		{newest, "v0.25.3-148-g" + old[:7], false},    // newer
		{newest, "v0.25.3-150-g" + newest[:7], false}, // the same commit
		{old, "dev", false},                           // cannot tell
		{old, "v0.25.3-150-g1234567", false},          // unknown here: cannot tell
	} {
		if got := olderThanInstalled(root, c.build, c.installed); got != c.want {
			t.Errorf("build %s, installed %s: older %v, want %v", c.build[:7], c.installed, got, c.want)
		}
	}
}

// A staged maren that became older (a newer one came in meanwhile) is not
// swapped in: it is thrown away.
func TestApplyTideRefusesAStagedOlderMaren(t *testing.T) {
	_, root := tideRepo(t)
	old := mustGit(t, root, "rev-parse", "HEAD")
	newest := commitAndPush(t, root, "two")
	if _, err := config.RegisterRepo(name.Binary, root); err != nil {
		t.Fatal(err)
	}
	installed(t, "v0.25.3-150-g"+newest[:7])
	if err := os.MkdirAll(tideDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	staged := "v0.25.3-148-g" + old[:7]
	write(t, tideNext(), "an older maren")
	write(t, tideReady(), staged+"\nv0.25.3-140\n")

	// a newer (or the same) staged maren goes on to the swap
	for _, ok := range []string{"v0.25.3-152-g" + newest[:7] + "-dirty", "v0.25.3-150-g" + newest[:7]} {
		if err := refuseStagedOlder(ok); err != nil {
			t.Errorf("staged %s refused: %v", ok, err)
		}
	}
	if !exists(tideNext()) {
		t.Fatal("a staged maren was thrown away")
	}

	err := applyTide()
	if err == nil || !strings.Contains(err.Error(), "did not bring in "+name.Binary+" "+staged) {
		t.Fatalf("applyTide of an older maren: %v", err)
	}
	if exists(tideNext()) || readyTide() != "" {
		t.Error("the older maren is still staged")
	}
}
