package deck

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/havluma/carrier/msg"
)

// Two harbors (the harbor and one of harbors_also) speak to the captain: each answer takes the place of
// its own harbor's words, under its own name; the other's echo of the captain's words is not shown again.
func TestTwoHarborsDistinctNames(t *testing.T) {
	var buf bytes.Buffer
	m := New(Config{})
	m.attach(&buf, 100)
	at := time.Now()
	line := func(vessel, id string, kind msg.Kind, from, to, about, text string) News {
		return News{Voice: &Voice{Vessel: vessel, ID: id, Line: msg.Voice{Time: at, Message: msg.Message{Kind: kind, From: from, To: to, About: about, Text: text}}}}
	}
	m.sent["7"] = true
	m.onNews([]News{
		line("harbor", "7", msg.Tell, "captain", "harbor", "", "hello both"),
		line("harbor·vant", "harbor·vant/0", msg.Tell, "captain", "harbor", "", "hello both"),
		line("harbor", "8", msg.Words, "harbor", "", "turn · re: 7", "local thinking\n"),
		line("harbor·vant", "harbor·vant/1", msg.Words, "harbor·vant", "", "turn · re: harbor·vant/0", "vant thinking\n"),
	})
	m.onNews([]News{
		line("harbor", "9", msg.Tell, "harbor", "captain", "re: 7", "LOCAL ANSWER"),
		line("harbor·vant", "harbor·vant/2", msg.Tell, "harbor·vant", "captain", "re: harbor·vant/0", "VANT ANSWER"),
		{Note: "harbor·vant: not reachable"},
	})
	screen := strip(m.restream())
	all := strip(buf.String()) + screen
	if !strings.Contains(screen, "harbor·vant") || !strings.Contains(screen, "VANT ANSWER") || !strings.Contains(screen, "LOCAL ANSWER") {
		t.Fatalf("not both answers, under their names:\n%s", all)
	}
	if strings.Count(screen, "~ draft") != 2 || strings.Index(screen, "thinking") > strings.Index(screen, "ANSWER") { // look-6: drafts stay
		t.Errorf("a draft was replaced or comes after the answers:\n%s", screen)
	}
	if strings.Count(all, "hello both") != 0 || !strings.Contains(all, "not reachable") {
		t.Errorf("the captain's words shown again or no note:\n%s", all)
	}
	vant := screen[strings.Index(screen, "harbor·vant"):]
	if !strings.Contains(vant, "VANT ANSWER") || strings.Contains(screen[:strings.Index(screen, "harbor·vant")], "VANT") {
		t.Errorf("vant's answer not under its name:\n%s", screen)
	}
}
