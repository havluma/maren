package deck

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/havluma/carrier/msg"
)

// Everything that arrives in one pass is one print: each print wipes (ESC[J) and repaints the
// whole live region, so a burst of pieces flickered.
func TestArrivalsInOnePassAreOnePrint(t *testing.T) {
	var buf bytes.Buffer
	m := New(Config{})
	m.attach(&buf, 100)
	at := time.Now()
	line := func(vessel, id string, kind msg.Kind, from, to, text string) News {
		return News{Voice: &Voice{Vessel: vessel, ID: id, Line: msg.Voice{Time: at, Message: msg.Message{Kind: kind, From: from, To: to, Text: text}}}}
	}
	buf.Reset()
	m.onNews([]News{
		line("wick", "1", msg.Words, "wick", "", "one\n"),
		line("goldholm", "2", msg.Words, "goldholm", "", "two\n"),
		line("wick", "3", msg.Words, "wick", "", "three\n"),
		line("wick", "4", msg.Tell, "wick", "captain", "FOUR"),
		line("goldholm", "5", msg.Tell, "goldholm", "captain", "FIVE"),
	})
	out := buf.String()
	if n := strings.Count(out, "\x1b[J"); n != 1 {
		t.Errorf("%d wipes of the region for one pass, want 1", n)
	}
	for _, w := range []string{"one", "two", "three", "FOUR", "FIVE"} {
		if !strings.Contains(out, w) {
			t.Errorf("%q not printed:\n%s", w, out)
		}
	}
}
