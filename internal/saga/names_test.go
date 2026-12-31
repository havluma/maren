package saga

import (
	"strings"
	"testing"
)

func TestCandidatesAreDrawnFromTheGoalAndStable(t *testing.T) {
	a := Candidates("fix the login redirect bug")
	if !strings.HasPrefix(a[0], "Mend") && !strings.HasPrefix(a[0], "Patch") {
		t.Errorf("a fix should be named for mending, got %s", a[0])
	}
	b := Candidates("fix the login redirect bug")
	if strings.Join(a[:20], ",") != strings.Join(b[:20], ",") {
		t.Error("the same goal should give the same names")
	}
	seen := map[string]bool{}
	for _, c := range a {
		if seen[Key(c)] {
			t.Fatalf("candidate %s comes twice", c)
		}
		seen[Key(c)] = true
		if err := ValidName(c); err != nil {
			t.Fatalf("candidate %q is not a valid name: %v", c, err)
		}
	}
	if len(a) < len(prefixes)*len(suffixes) {
		t.Errorf("only %d candidates", len(a))
	}
	if got := join("Moss", "sund"); got != "Mossund" {
		t.Errorf("join = %s", got)
	}
	if got := join("Rune", "ey"); got != "Runey" {
		t.Errorf("join = %s", got)
	}
}
