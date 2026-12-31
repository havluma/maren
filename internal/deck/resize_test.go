package deck

import (
	"strings"
	"testing"
	"time"

	"github.com/havluma/carrier/term"
)

// A resize redraws only the footer: the history is not wiped (no ESC[3J) nor written again.
func TestResizeDoesNotRewriteHistory(t *testing.T) {
	x := newFixture(t, nil)
	x.waitFor("Wick landed")
	x.waitFor("tell the harbor")
	time.Sleep(50 * time.Millisecond)
	n := len(x.out.String())
	x.ev <- term.Event{Type: term.ResizeEvent, W: 140, H: 40}
	time.Sleep(400 * time.Millisecond) // longer than any wait before a redraw
	after := x.out.String()[n:]
	if strings.Contains(after, "\x1b[3J") || strings.Contains(strip(after), "Wick landed") {
		t.Errorf("the resize rewrote the history: %q", after)
	}
	x.leave()
}
