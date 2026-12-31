package deck

import (
	"bytes"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/havluma/carrier/msg"
	"github.com/havluma/carrier/width"
)

// Each turn's head says its cause, "↳ <cause>" in sea grey, whole: a turn a tell started, a
// wake, and the captain's (no by:, so no cause), at 100 columns, "shop-api" the longest name.
func TestTurnHeadsSayTheirCause(t *testing.T) {
	const cols, h = 100, 40
	var buf bytes.Buffer
	m := New(Config{Person: "Ada"})
	m.attach(&buf, cols)
	m.h = h
	m.start()
	at := m.started
	say := func(vessel, id string, d time.Duration, mm msg.Message) {
		m.onNews([]News{{Voice: &Voice{Vessel: vessel, ID: id, Line: msg.Voice{Time: at.Add(d), Message: mm}}}})
	}
	say("shop-api", "", 0, msg.Message{Kind: msg.Tell, From: "shop-api", To: "harbor", Text: "the ledger is closed"})
	say("harbor", "", time.Second, msg.Message{Kind: msg.Words, From: "harbor", About: "turn · by: shop-api tell", Text: "noting the ledger\n"})
	say("shop-api", "", 2*time.Second, msg.Message{Kind: msg.Words, From: "shop-api", About: "turn · by: wake 3", Text: "looking again at the queue\n"})
	say("shop-api", "", 3*time.Second, msg.Message{Kind: msg.Made, From: "shop-api", About: "turn · by: wake 3", Text: "the queue is empty"})
	say("harbor", "120", 4*time.Second, msg.Message{Kind: msg.Tell, From: "captain", To: "harbor", Text: "how is the sea"})
	say("harbor", "", 5*time.Second, msg.Message{Kind: msg.Words, From: "harbor", About: "turn · re: 120", Text: "looking at the sea\n"})
	m.draw()
	frame := strings.Join(screenH(buf.String(), cols, h), "\n")
	for _, want := range []string{
		`\nharbor  \d\d:\d\d  ~ draft  ↳ shop-api tell\nnoting the ledger\n`,
		`\nshop-api  \d\d:\d\d  ~ draft  ↳ wake 3\nlooking again at the queue\n`,
		`\nshop-api  \d\d:\d\d  report  ↳ wake 3\nthe queue is empty\n`,
		`\nharbor → Ada  \d\d:\d\d  ~ draft\nlooking at the sea\n`, // the captain's: no by:, no ping, no cause
	} {
		if !regexp.MustCompile(want).MatchString(frame) {
			t.Errorf("no %q (whole, on one row) in the frame:\n%s", want, frame)
		}
	}
	if strings.Count(frame, "↳") != 3 {
		t.Errorf("not three causes:\n%s", frame)
	}
	for _, row := range strings.Split(frame, "\n") {
		if width.String(row) > cols || strings.Contains(row, "↳") && strings.Contains(row, "…") {
			t.Errorf("row over %d columns or cut: %q", cols, row)
		}
	}
	if grey := sgr("38", 245) + "m↳ wake 3"; !strings.Contains(buf.String(), grey) {
		t.Errorf("the cause is not in sea grey (%q)", grey)
	}
}

// A vessel's turn from a thread (vessel's About "turn · re: 120 · by: harbor tell") shows the
// captain's line it belongs to as its cause, with no "→ <person>"; the harbor's answer stays as it was.
func TestAVesselsReportShowsItsThread(t *testing.T) {
	const cols, h = 100, 40
	var buf bytes.Buffer
	m := New(Config{Person: "Ada"})
	m.attach(&buf, cols)
	m.h = h
	m.start()
	at := m.started
	say := func(vessel, id string, d time.Duration, mm msg.Message) {
		m.onNews([]News{{Voice: &Voice{Vessel: vessel, ID: id, Line: msg.Voice{Time: at.Add(d), Message: mm}}}})
	}
	say("harbor", "120", 0, msg.Message{Kind: msg.Tell, From: "captain", To: "harbor", Text: "s13 ping: answer one word: alive"})
	say("harbor", "121", time.Second, msg.Message{Kind: msg.Tell, From: "harbor", To: "captain", About: "re: 120", Text: "alive"})
	say("shop-api", "", 2*time.Second, msg.Message{Kind: msg.Words, From: "shop-api", About: "turn · re: 120 · by: harbor tell", Text: "checking the ledger\n"})
	say("shop-api", "", 3*time.Second, msg.Message{Kind: msg.Made, From: "shop-api", About: "turn · re: 120 · by: harbor tell", Text: "the ledger is closed"})
	m.draw()
	frame := strings.Join(screenH(buf.String(), cols, h), "\n")
	for _, want := range []string{
		`\nharbor  \d\d:\d\d · a ping\n▌ alive\n`, // the harbor's answer: as before
		`\nshop-api  \d\d:\d\d  ~ draft  ↳ a ping\nchecking the ledger\n`,
		`\nshop-api  \d\d:\d\d  report  ↳ a ping\nthe ledger is closed\n`,
	} {
		if !regexp.MustCompile(want).MatchString(frame) {
			t.Errorf("no %q in the frame:\n%s", want, frame)
		}
	}
	if regexp.MustCompile(`shop-api → Ada`).MatchString(frame) {
		t.Errorf("a vessel's turn says → Ada:\n%s", frame)
	}
}
