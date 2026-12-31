package deck

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/havluma/carrier/msg"
)

// look-15: after a tide the console before's stream stays on the screen, and each harbor's
// follow starts again with its last messages: what came before the new console started is
// drawn there already, so it is not drawn again (the captain saw the 16:56:02 answer twice, and old
// lines of both harbors under the newest). What comes after the start is drawn.
func TestTideResumeDrawsNothingTwice(t *testing.T) {
	t.Setenv(resumedEnv, "1")
	var buf bytes.Buffer
	m := New(Config{Last: 40})
	m.attach(&buf, 100)
	m.start()
	line := func(vessel, name, id string, at time.Time, from, to, text string) News {
		return News{Voice: &Voice{Vessel: vessel, Name: name, ID: id, Line: msg.Voice{Time: at, Message: msg.Message{Kind: msg.Tell, From: from, To: to, About: "re: 1", Text: text}}}}
	}
	before, after := m.started.Add(-20*time.Second), m.started.Add(2*time.Second)
	m.onNews([]News{
		line("harbor", "harbor·laptop", "10", before, "harbor", "captain", "OLD ANSWER"),
		line("harbor·vant", "", "harbor·vant/20", before, "harbor·vant", "harbor·laptop", "OLD VANT TELL"),
	})
	m.onNews([]News{line("harbor", "harbor·laptop", "30", after, "harbor", "captain", "NEW ANSWER")})
	all := strip(buf.String())
	if strings.Contains(all, "OLD") {
		t.Errorf("a line the console before drew is drawn again after the tide:\n%s", all)
	}
	if !strings.Contains(all, "NEW ANSWER") {
		t.Errorf("a line after the start is not drawn:\n%s", all)
	}
}

// look-15: a tell between the harbor homes is in both voices (the sender's own line, the
// receiver's copy); the console shows each home's own lines only, so it is drawn once, from
// the sender's log. A home's words relayed into the other's voice are not drawn either.
func TestHarborHomesOwnLinesOnly(t *testing.T) {
	var buf bytes.Buffer
	m := New(Config{})
	m.attach(&buf, 100)
	at := time.Now()
	line := func(vessel, name, id string, kind msg.Kind, from, to, text string) News {
		return News{Voice: &Voice{Vessel: vessel, Name: name, ID: id, Line: msg.Voice{Time: at, Message: msg.Message{Kind: kind, From: from, To: to, Text: text}}}}
	}
	m.onNews([]News{
		line("harbor", "harbor·laptop", "1", msg.Tell, "harbor", "harbor-vant", "LAPTOP TELL"),
		line("harbor·vant", "", "harbor·vant/1", msg.Tell, "harbor-laptop", "harbor", "LAPTOP TELL"),
		line("harbor·vant", "", "harbor·vant/2", msg.Tell, "harbor·vant", "harbor-laptop", "VANT TELL"),
		line("harbor", "harbor·laptop", "2", msg.Tell, "harbor-vant", "harbor", "VANT TELL"),
		line("harbor·vant", "", "harbor·vant/3", msg.Words, "harbor-laptop", "harbor", "RELAYED\n"),
	})
	all := strip(buf.String())
	for _, s := range []string{"LAPTOP TELL", "VANT TELL"} {
		if n := strings.Count(all, s); n != 1 {
			t.Errorf("%s drawn %d times:\n%s", s, n, all)
		}
	}
	if strings.Contains(all, "RELAYED") {
		t.Errorf("a relayed words line drawn:\n%s", all)
	}
}
