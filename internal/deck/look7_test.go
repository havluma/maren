package deck

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/havluma/carrier/msg"
	"github.com/havluma/carrier/width"
)

// look-7: at 200 columns the conversation is a centred column, 110 wide: a vessel's line starts
// at its left margin, and so do the captain's words (plain, no box); at 100 columns, no margin.
func TestLook7CentredColumn(t *testing.T) {
	for _, w := range []int{200, 100} {
		var buf bytes.Buffer
		m := New(Config{})
		m.attach(&buf, w)
		at := time.Now()
		m.onNews([]News{
			{Voice: &Voice{Vessel: "harbor", ID: "1", Line: msg.Voice{Time: at, Message: msg.Message{Kind: msg.Tell, From: "captain", To: "harbor", Text: "WORDS"}}}},
			{Voice: &Voice{Vessel: "wick", ID: "2", Line: msg.Voice{Time: at, Message: msg.Message{Kind: msg.Tell, From: "wick", To: "harbor", Text: "TALK"}}}},
		})
		margin := map[int]int{200: 45, 100: 0}[w]
		var talk, words string
		for _, l := range strings.Split(strip(m.restream()), "\n") {
			if strings.Contains(l, "wick ▸ harbor: TALK") {
				talk = l
			}
			if strings.Contains(l, "WORDS") {
				words = l
			}
		}
		if i := strings.Index(talk, "wick ▸ harbor: TALK"); i < 0 || width.String(talk[:i]) != margin+4 { // look slice 2: a lane, 4 in (look1: its time in the margin before it)
			t.Errorf("%d cols: the vessel's lane does not start at the margin %d + 4: %q", w, margin, talk)
		}
		if i := strings.Index(words, "▌ WORDS"); i < 0 || width.String(words[:i]) != margin { // his bar at the margin
			t.Errorf("%d cols: the captain's words do not start at the margin %d: %q", w, margin, words)
		}
	}
}
