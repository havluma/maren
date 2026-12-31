package deck

import (
	"strings"
	"testing"
	"time"
)

// One accent: an answer to the captain (no "re:") has no accent band (amber = needs you only), its head
// in the harbor's teal, from any home; his own words in his own colour; talk heads name each speaker in its voice (the captain, 16:08).
func TestLook12OneAccent(t *testing.T) {
	r, at, s := renderer{W: 100}, time.Now(), styles(100, false)
	for _, rows := range [][]string{liveReply(r, "Ada", "harbor·laptop", at, at, "x"), liveReply(r, "Ada", "harbor·vant", at, at, "x")} {
		if !strings.Contains(rows[1], "1;"+s.fg(laptop)+"mharbor") {
			t.Errorf("the answer's head is not the harbor's teal: %q", rows)
		}
		noAccentBand(t, rows)
	}
	if h := liveWords(r, "Ada", at, at, "x")[1]; !strings.Contains(h, "1;"+s.fg(personHue)+"mada") || strings.Contains(h, s.fg(orange)) {
		t.Errorf("the captain's head is not his own colour: %q", h)
	}
	if h := liveTalk(r, "harbor·vant", "harbor·vant → captain", "tell", at, at, "x")[1]; !strings.Contains(h, s.fg(vant)+"mharbor·vant") || !strings.Contains(h, s.fg(personHue)+"mcaptain") {
		t.Errorf("a tell's head does not name each speaker in its voice: %q", h)
	}
}
