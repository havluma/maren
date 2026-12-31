package deck

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

// The captain 16:40: a long need is wrapped onto as many rows as it needs, never cut with "…".
func TestNeedsWrapNeverCut(t *testing.T) {
	const w, h = 100, 40
	var words []string
	for i := 0; len(strings.Join(words, " ")) < 70; i++ {
		words = append(words, fmt.Sprintf("step%02d", i))
	}
	need := strings.Join(words, " ") + " " + strings.Repeat("Z", 105) // ~180 chars, one word longer than a row
	var buf bytes.Buffer
	m := New(Config{})
	m.attach(&buf, w)
	m.h = h
	m.start()
	m.takeLive(Sea{Needs: []string{need}})
	m.draw()
	scr := screenH(buf.String(), w, h)
	frame := strings.Join(scr, "\n")
	if strings.Contains(strings.ReplaceAll(frame, "tell the harbor…", ""), "…") { // the box's own placeholder is not a cut
		t.Errorf("the need is cut with …:\n%s", frame)
	}
	n := 0
	for _, r := range scr {
		if strings.Contains(r, "step") || strings.Contains(r, "ZZ") {
			n++
		}
	}
	if n < 2 {
		t.Errorf("need on %d rows, want ≥2:\n%s", n, frame)
	}
	flat := strings.Join(strings.Fields(frame), " ")
	for _, wd := range words {
		if !strings.Contains(frame, wd) {
			t.Errorf("%q missing from the frame:\n%s", wd, frame)
		}
	}
	if got := strings.Count(strings.ReplaceAll(flat, " ", ""), "Z"); got != 105 {
		t.Errorf("%d of 105 Z in the frame:\n%s", got, frame)
	}
	t.Logf("rows=%d", n)
}
