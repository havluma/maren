package deck

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/havluma/carrier/msg"
	"github.com/havluma/carrier/term"
)

// look-16: F2 goes round four views (all, no drafts, chat + vessels, only chat); each line
// is classified from its kind, from and to, and the view chosen comes back after a restart.
func TestViewKindsAndCycle(t *testing.T) {
	line := func(vessel string, k msg.Kind, from, to string) Voice {
		return Voice{Vessel: vessel, Line: msg.Voice{Message: msg.Message{Kind: k, From: from, To: to}}}
	}
	samples := []struct {
		v    Voice
		want kind
	}{
		{line("harbor", msg.Tell, "captain", "harbor"), kPerson},           // the captain's tell
		{line("harbor", msg.Done, "harbor", "captain"), kPerson},           // harbor → the captain
		{line("harbor", msg.Tell, "harbor", "selfup-1"), kVessel},          // a tell to a deckhand
		{line("selfup-1", msg.Made, "", ""), kVessel},                      // a deckhand's made
		{line("harbor", msg.Ask, "selfup-1", "harbor"), kVessel},           // a deckhand asks
		{line("harbor", msg.Tell, "harbor", "harbor-vant"), kInner},        // laptop → vant
		{line("harbor·vant", msg.Tell, "harbor", "harbor·laptop"), kInner}, // vant → laptop
		{line("harbor·vant", msg.Words, "harbor", ""), kDraft},             // ~ draft
		{line("selfup-1", msg.Words, "", ""), kDraft},
	}
	for _, s := range samples {
		if got := voiceKind(s.v); got != s.want {
			t.Errorf("%+v: kind %d, want %d", s.v.Line, got, s.want)
		}
	}

	file := filepath.Join(t.TempDir(), "deck-view")
	m := New(Config{ViewFile: file})
	m.attach(&buffer{}, 100)
	// what each view shows of kinds a, b, c, d, in the order F2 goes
	want := []struct{ name, shows string }{
		{"all", "abcd"}, {"no drafts", "abc"}, {"chat + vessels", "ab"}, {"only chat", "a"}, {"all", "abcd"},
	}
	for i, w := range want {
		if i > 0 {
			m.onEvent(term.F(2, 0))
		}
		shows := ""
		for k := kPerson; k <= kDraft; k++ {
			if m.shows(k) {
				shows += string(rune('a' + k))
			}
		}
		if views[m.view].name != w.name || shows != w.shows || !strings.Contains(m.box.KeysHint, "F2 view: "+w.name) {
			t.Errorf("view %d: %q shows %q (hint %q), want %q showing %q", i, views[m.view].name, shows, m.box.KeysHint, w.name, w.shows)
		}
	}
	m.onEvent(term.F(2, 0)) // no drafts, then a new console
	if again := New(Config{ViewFile: file}); views[again.view].name != "no drafts" {
		t.Errorf("after a restart the view is %q, want %q", views[again.view].name, "no drafts")
	}

	// a hidden line is held: the switch draws it, once, from what is held
	out := &buffer{}
	m.attach(out, 100)
	m.view = 3 // only chat
	m.printVoices([]Voice{{Vessel: "harbor", Line: msg.Voice{Message: msg.Message{Kind: msg.Tell, From: "harbor", To: "selfup-1", Text: "build the view"}}}})
	if strings.Contains(strip(out.String()), "build the view") {
		t.Errorf("only chat shows a tell to a deckhand")
	}
	m.onEvent(term.F(2, 0)) // all
	if n := strings.Count(strip(out.String()), "build the view"); n != 1 {
		t.Errorf("after the switch to all the tell is drawn %d times, want 1", n)
	}
}

// The person's role value is "captain": a line from or to "captain" is the
// person's, like one from or to the legacy role of older messages (any case).
func TestCaptainIsThePerson(t *testing.T) {
	for _, who := range []string{"captain", "Captain", "erik"} { // "erik": the legacy role
		from := Voice{Vessel: "harbor", Line: msg.Voice{Message: msg.Message{Kind: msg.Tell, From: who, To: "harbor"}}}
		to := Voice{Vessel: "harbor", Line: msg.Voice{Message: msg.Message{Kind: msg.Done, From: "harbor", To: who}}}
		for _, v := range []Voice{from, to} {
			if got := voiceKind(v); got != kPerson {
				t.Errorf("%s -> %s: kind %d, want %d (the person's)", v.Line.From, v.Line.To, got, kPerson)
			}
		}
	}
}
