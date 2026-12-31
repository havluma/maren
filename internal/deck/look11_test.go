package deck

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/havluma/carrier/msg"
	"github.com/havluma/carrier/width"
)

// look-11: at 200 columns a chat: the answer is shaped as the captain's words (a bar "▌", no box); a
// vessel's line to a vessel has no box.
func TestLook11ChatBoxes(t *testing.T) {
	var buf bytes.Buffer
	m := New(Config{})
	m.attach(&buf, 200)
	at := time.Now()
	v := func(vessel string, mm msg.Message) News {
		return News{Voice: &Voice{Vessel: vessel, Line: msg.Voice{Time: at, Message: mm}}}
	}
	m.onNews([]News{
		v("harbor", msg.Message{Kind: msg.Tell, From: "captain", To: "harbor", Text: "WORDS"}),
		v("harbor", msg.Message{Kind: msg.Tell, From: "harbor", To: "captain", Text: "ANSWER"}),
		v("wick", msg.Message{Kind: msg.Tell, From: "wick", To: "sea", Text: "TALK"}),
	})
	left := 45
	rows := map[string]string{}
	for _, l := range strings.Split(strip(m.restream()), "\n") {
		for _, k := range []string{"WORDS", "ANSWER", "TALK", "wick ▸ sea"} {
			if strings.Contains(l, k) {
				rows[k] = l
			}
		}
	}
	for _, k := range []string{"WORDS", "ANSWER"} {
		if b := rows[k]; !strings.Contains(b, "▌ "+k) || width.String(b[:strings.Index(b, "▌")]) != left || strings.ContainsAny(b, "│╭╮╰╯") {
			t.Errorf("%s: not a bar \"▌\" without a box: %q", k, b)
		}
	}
	for _, k := range []string{"TALK", "wick ▸ sea"} { // look slice 2: vessel to vessel, a lane
		if l := rows[k]; l == "" || strings.ContainsAny(l, "│╭╮╰╯┊─") {
			t.Errorf("the vessel's line %q has a box or a bar: %q", k, l)
		}
	}
}
