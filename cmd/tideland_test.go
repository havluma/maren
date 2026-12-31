package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/havluma/maren/internal/git"
	"github.com/havluma/maren/internal/testmain"
)

// tideRepo makes an "origin" (bare) and maren's main checkout cloned from it,
// in a sandbox maren home.
func tideRepo(t *testing.T) (origin, root string) {
	t.Helper()
	t.Setenv("MAREN_HOME", filepath.Join(t.TempDir(), "home"))
	for k, v := range map[string]string{"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@t", "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t"} {
		t.Setenv(k, v)
	}
	// a copy of the one made once for all tests: a file copy is much
	// cheaper than the dozen git processes that make it
	dir := t.TempDir()
	if err := testmain.CopyFixture(dir, "tide", makeTideTemplate); err != nil {
		t.Fatal(err)
	}
	origin, root = filepath.Join(dir, "origin.git"), filepath.Join(dir, "maren")
	mustGit(t, root, "remote", "set-url", "origin", origin)
	return origin, root
}

// makeTideTemplate makes the origin and the main checkout in dir, once per
// test run (testmain.Fixture).
func makeTideTemplate(dir string) error {
	origin, root := filepath.Join(dir, "origin.git"), filepath.Join(dir, "maren")
	steps := []struct {
		dir  string
		args []string
	}{
		{dir, []string{"init", "-q", "--bare", "--initial-branch=main", origin}},
		// a push runs git on the origin without the test's settings (TestMain)
		{origin, []string{"config", "receive.autogc", "false"}},
		{origin, []string{"config", "maintenance.auto", "false"}},
		{dir, []string{"clone", "-q", origin, root}},
		{root, []string{"checkout", "-q", "-b", "main"}},
	}
	for _, st := range steps {
		if _, err := git.Run(st.dir, st.args...); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("one\n"), 0o644); err != nil {
		return err
	}
	for _, args := range [][]string{{"add", "."}, {"commit", "-q", "-m", "start"}, {"push", "-q", "origin", "main"}} {
		if _, err := git.Run(root, args...); err != nil {
			return err
		}
	}
	return nil
}

func mustGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := git.Run(dir, args...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func tideEventTexts() string {
	var out []string
	for _, e := range tideEvents(time.Time{}) {
		out = append(out, e.Kind+": "+e.Text)
	}
	return strings.Join(out, "\n")
}

func TestTideLockAndRetry(t *testing.T) {
	t.Setenv("MAREN_HOME", t.TempDir())
	release, err := lockLanding()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lockLanding(); err == nil {
		t.Error("a second landing got the lock")
	}
	release()
	// a lock left by a landing that died is taken over
	_ = os.WriteFile(landingLock(), []byte("999999999"), 0o644)
	release, err = lockLanding()
	if err != nil {
		t.Fatalf("stale lock: %v", err)
	}
	release()
}

// Two consoles land the same tide: while one holds the landing lock, the
// other's applyTide does not go on to the swap (3 Dec: both swapped).
func TestApplyTideTakesTheLandingLock(t *testing.T) {
	t.Setenv("MAREN_HOME", t.TempDir())
	release, err := lockLanding() // the first console lands
	if err != nil {
		t.Fatal(err)
	}
	err = applyTide() // the second
	if err == nil || !strings.Contains(err.Error(), "a landing runs already") {
		t.Errorf("second console while one lands: %v", err)
	}
	release()
	err = applyTide()
	if err == nil || strings.Contains(err.Error(), "landing") {
		t.Errorf("alone: %v", err) // no tide prepared here: that is all it says
	}
	if rel, err := lockLanding(); err != nil {
		t.Errorf("applyTide left the lock: %v", err)
	} else {
		rel()
	}
}
