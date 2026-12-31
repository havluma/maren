package deck

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/havluma/carrier/msg"
	"github.com/havluma/carrier/term"
)

// deck-reflow.log says the width the deck wraps at (console.log no longer does): at the start
// and at each resize, so a cut row can be laid against the window's real width.
func TestConsoleLogSaysTheWidth(t *testing.T) {
	log := filepath.Join(t.TempDir(), "deck-reflow.log")
	m := New(Config{ReflowLog: log})
	m.attach(&bytes.Buffer{}, 160)
	m.h = 40
	m.start()
	m.onEvent(term.Event{Type: term.ResizeEvent, W: 120, H: 30})
	b, _ := os.ReadFile(log)
	all := string(b)
	for _, want := range []string{"start h=40 w=160", "resize w=120 h=30"} {
		if !strings.Contains(all, want) {
			t.Errorf("console log has no %q:\n%s", want, all)
		}
	}
}

// Nothing cut (the captain's rule): a long answer paragraph and a long "⟲ cmd" row, played on a
// terminal cols wide, show every word, at 160 and 100 columns, in the column and full (F3).
func TestLongRowsAreNeverCutOnScreen(t *testing.T) {
	var ans, cmd []string
	for i := 0; i < 90; i++ {
		ans = append(ans, fmt.Sprintf("a%03d", i))
	}
	for i := 0; i < 60; i++ {
		cmd = append(cmd, fmt.Sprintf("c%03d", i))
	}
	command := "cd scratch/x && git log --format=" + strings.Join(cmd, " ")
	for _, cols := range []int{160, 100} {
		for _, full := range []bool{false, true} {
			t.Run(fmt.Sprintf("cols%d-full%t", cols, full), func(t *testing.T) {
				const h = 60
				var buf bytes.Buffer
				m := New(Config{})
				m.attach(&buf, cols)
				m.h = h
				m.start()
				if full {
					m.onEvent(term.F(3, 0))
				}
				m.onNews([]News{{Voice: &Voice{Vessel: "island", Line: msg.Voice{Time: m.started, Message: msg.Message{Kind: msg.Tell, From: "island", To: "captain", Text: strings.Join(ans, " ")}}}}})
				m.onNews([]News{{Doing: command}})
				m.draw()
				scr := screenH(buf.String(), cols, h)
				for i, r := range strings.FieldsFunc(strip(buf.String()), func(c rune) bool { return c == '\n' || c == '\r' }) {
					if n := len([]rune(strings.TrimRight(r, " \r"))); n > cols {
						t.Errorf("row %d is %d wide, over %d: %q", i, n, cols, r)
					}
				}
				all := " " + strings.Join(scr, " ") + " "
				for _, w := range append(ans, cmd...) {
					if !strings.Contains(all, w+" ") {
						t.Errorf("%q is not on the screen:\n%s", w, strings.Join(scr, "\n"))
						break
					}
				}
			})
		}
	}
}
