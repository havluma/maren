package launch

import (
	"strings"
	"testing"
)

func TestTmuxSession(t *testing.T) {
	has := func(names ...string) func(string) bool {
		return func(s string) bool {
			for _, n := range names {
				if n == s {
					return true
				}
			}
			return false
		}
	}
	for _, c := range []struct {
		have   []string
		want   string
		exists bool
	}{
		{nil, "maren", false},
		{[]string{"maren"}, "maren", true},
		{[]string{"maren"}, "maren", true},
		{[]string{"maren", "maren"}, "maren", true},
	} {
		got := tmuxSession(has(c.have...))
		if got.name != c.want || got.exists != c.exists {
			t.Errorf("have %v: got %+v, want %s exists=%v", c.have, got, c.want, c.exists)
		}
	}
}

func TestTmuxArgs(t *testing.T) {
	argv := []string{"claude", "--resume", "x"}
	got := strings.Join(tmuxArgs(tmuxSess{"maren", true}, "api/fix", "/w", argv), " ")
	if want := "new-window -t =maren: -n api/fix -c /w -- claude --resume x"; got != want {
		t.Errorf("existing session: %q, want %q", got, want)
	}
	got = strings.Join(tmuxArgs(tmuxSess{"maren", false}, "api/fix", "/w", argv), " ")
	if want := "new-session -d -s maren -n api/fix -c /w -- claude --resume x"; got != want {
		t.Errorf("new session: %q, want %q", got, want)
	}
}
