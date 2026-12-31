package deck

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/havluma/carrier/msg"
	"github.com/havluma/carrier/term"
)

// a long talk, so the stream is higher than the screen
func longTalk(c *Config) {
	now := time.Now()
	for i := 0; i < 40; i++ {
		_ = msg.AppendVoice(fixtureVoice, now.Add(time.Duration(i)*time.Second-9*time.Minute), msg.Message{Kind: msg.Tell, From: "captain", To: "harbor", Text: fmt.Sprint("question number ", i)})
		_ = msg.AppendVoice(fixtureVoice, now.Add(time.Duration(i)*time.Second-9*time.Minute+time.Second), msg.Message{Kind: msg.Tell, From: "harbor", To: "captain", Text: fmt.Sprint("answer number ", i)})
	}
}

func pressed(x *fixture, code term.Code, mod term.Mod) { x.ev <- term.Key(code, mod) }

// PgUp pages back through the stream on the held screen, new lines do not move
// the view but are counted, End (the box is empty) goes back to the live end,
// where what waited is printed. Idle writes nothing at any point.
func TestPageKeysScrollTheStream(t *testing.T) {
	var ch chan News
	x := newFixtureH(t, 20, func(c *Config) { longTalk(c); ch = pushes(c) })
	x.waitFor("tell the harbor")
	time.Sleep(50 * time.Millisecond)
	if strings.Contains(x.out.String(), "\x1b[?1049h") {
		t.Fatal("the stream is not held before a key")
	}

	pressed(x, term.CodePgUp, 0)
	x.waitFor("looking back · End to follow")
	if !strings.Contains(x.out.String(), "\x1b[?1049h") {
		t.Error("the stream is held on the alternate screen")
	}

	ch <- News{Voice: &Voice{Vessel: "harbor", ID: "9999", Line: msg.Voice{Time: time.Now(), Message: msg.Message{Kind: msg.Tell, From: "harbor", To: "captain", Text: "Gold landed at 14:02."}}}}
	x.waitFor("↓ 2 new · End to follow") // an answer, shaped as the captain's words: its head, its text
	if strings.Contains(strip(x.out.String()), "Gold landed at 14:02.") {
		t.Error("a new line moved the view")
	}

	// idle while held: nothing is written
	time.Sleep(50 * time.Millisecond)
	n := len(x.out.String())
	time.Sleep(200 * time.Millisecond)
	if got := len(x.out.String()); got != n {
		t.Errorf("%d bytes written while idle and held: %q", got-n, x.out.String()[n:])
	}

	// Up/Down stay with the box: they do not scroll
	pressed(x, term.CodeUp, 0)
	pressed(x, term.CodeDown, 0)
	time.Sleep(50 * time.Millisecond)
	if w := strip(x.out.String()[n:]); strings.Contains(w, "▌") || strings.Contains(w, "new") {
		t.Errorf("Up/Down moved the view: %q", w)
	}

	pressed(x, term.CodeEnd, 0) // the box is empty
	x.waitFor("Gold landed at 14:02.")
	if !strings.Contains(x.out.String(), "\x1b[?1049l") {
		t.Error("End leaves the held screen")
	}
	time.Sleep(50 * time.Millisecond)
	n = len(x.out.String())
	time.Sleep(200 * time.Millisecond)
	if got := len(x.out.String()); got != n {
		t.Errorf("%d bytes written while idle and live", got-n)
	}
	x.leave()
}

func TestCtrlHomeAndCtrlEndAndTheWheel(t *testing.T) {
	x := newFixtureH(t, 20, longTalk)
	x.waitFor("answer number 39")
	pressed(x, term.CodeHome, term.ModCtrl)
	x.waitFor("looking back · End to follow")
	x.waitFor("how is the tide today?") // the first of the stream
	x.ev <- term.Event{Type: term.MouseEvent, Wheel: 1}
	pressed(x, term.CodeEnd, term.ModCtrl)
	waitRaw(x, "[?1049l")
	x.leave()
}

// Sending a text goes back to the live end.
func TestSendingFollowsTheStreamAgain(t *testing.T) {
	x := newFixtureH(t, 20, longTalk)
	x.waitFor("answer number 39")
	pressed(x, term.CodePgUp, 0)
	x.waitFor("looking back")
	x.typeIn("status")
	x.send()
	x.waitFor("On it: status")
	if !strings.Contains(x.out.String(), "\x1b[?1049l") {
		t.Error("sending leaves the held screen")
	}
	x.leave()
}

// A tide does not swap in while the captain looks back.
func TestTideWaitsWhileLookingBack(t *testing.T) {
	m := New(Config{TideReady: func() string { return "x" }, ApplyTide: func() error { return nil }, Quiet: time.Nanosecond})
	m.lastKey = time.Now().Add(-time.Hour)
	if why := m.tideWhy(); why != "" {
		t.Fatalf("a quiet moment: %q", why)
	}
	m.pane.Add(make([]string, 100))
	m.pane.Up(1, 10)
	if why := m.tideWhy(); !strings.Contains(why, "look back") {
		t.Errorf("why = %q", why)
	}
}

// waitRaw waits for bytes (escape sequences) in what was written.
func waitRaw(x *fixture, what string) {
	x.t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for !strings.Contains(x.out.String(), what) {
		if time.Now().After(deadline) {
			x.t.Fatalf("never wrote %q", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}
