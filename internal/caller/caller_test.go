package caller

import "testing"

// The person's role reads as PersonRole and as the legacy role of older messages, any case;
// prose names a role noun with "the" and a name alone.
func TestPersonRoleAndRef(t *testing.T) {
	for _, s := range []string{"captain", "Captain", legacyRole, "ERIK"} {
		if !IsPerson(s) {
			t.Errorf("IsPerson(%q) = false", s)
		}
	}
	if IsPerson("harbor") || IsPerson("") {
		t.Error("IsPerson takes another role for the person")
	}
	if got := PersonRef("captain"); got != "the captain" {
		t.Errorf("PersonRef(captain) = %q", got)
	}
	if got := PersonRef("Ada"); got != "Ada" {
		t.Errorf("PersonRef(Ada) = %q", got)
	}
}

func TestOrigin(t *testing.T) {
	cases := []struct {
		why  string
		env  map[string]string
		want string
	}{
		{"a plain call in a terminal", nil, You},
		{"the harbor's agent", map[string]string{Internal: "1", "MAREN_SESSION": "harbor/harbor"}, Harbor},
		{"the sea's agent", map[string]string{Internal: "1", "MAREN_SESSION": "sea/sea", "MAREN_ORIGIN": "sea"}, Sea},
		{"a session's agent (auto)", map[string]string{Internal: "1", "MAREN_SESSION": "maren/fix-x"}, Agent},
		{"a deckhand (session vars are cleared for it)", map[string]string{Internal: "1", "MAREN_CHORE": "pr-train"}, Deckhand},
		{"the girl's chore", map[string]string{Internal: "1", "MAREN_CHORE": "girl-1"}, Deckhand},
		{"an island agent (inherits the sea's session)", map[string]string{Internal: "1", "MAREN_SESSION": "sea/sea", "MAREN_ISLAND": "who-uses"}, Island},
		{"the server and what it starts", map[string]string{Internal: "1"}, Server},
		{"a command the console runs ", map[string]string{Internal: "1", "MAREN_TUI": "1"}, ""},
		{"a console pty", map[string]string{Internal: "1", "MAREN_IN_CONSOLE": "1", "MAREN_SESSION": "harbor/harbor"}, ""},
	}
	for _, c := range cases {
		if got := Origin(func(k string) string { return c.env[k] }); got != c.want {
			t.Errorf("%s: origin = %q, want %q", c.why, got, c.want)
		}
	}
}
