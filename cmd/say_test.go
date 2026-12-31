package cmd

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/havluma/maren/internal/name"
)

// errorf says its fixed text in the current name (#26): the values filled
// in (a repo called maren, a path) stay as they are, and %w still wraps.
func TestErrorfSaysTheName(t *testing.T) {
	t.Setenv("MAREN_HOME", t.TempDir())
	name.Forget()
	t.Cleanup(name.Forget)
	cause := errors.New("boom")
	err := errorf("repo %s at %s: %w (maren repo list, ~/.maren/config.toml)", "maren", `C:\src\maren`, cause)
	want := `repo maren at C:\src\maren: boom (maren repo list, ~/.maren/config.toml)`
	if err.Error() != want || !errors.Is(err, cause) {
		t.Errorf("errorf = %q (wraps: %v), want %q", err, errors.Is(err, cause), want)
	}
	if _, err := name.Dive("kraken", "", time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := say("Nothing waits for you. Start something new: maren new"); !strings.HasSuffix(got, "kraken new") {
		t.Errorf("say after a dive: %q", got)
	}
}
