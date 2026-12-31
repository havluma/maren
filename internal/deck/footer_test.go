package deck

import (
	"bytes"
	"strings"
	"testing"
)

// A footer that never moves: on the drawn screen the live blocks sit over the box, and the
// horizon line and the ⚑ needs rows are the last rows, under the box.
func TestFooterStatusAndNeedsUnderTheBox(t *testing.T) {
	const w, h = 100, 24
	var buf bytes.Buffer
	m := New(Config{})
	m.attach(&buf, w)
	m.h = h
	m.start()
	m.nextTide = "Mon 21:37"
	m.live = []LiveItem{{Deckhand: true, Name: "stream-look", What: "the look of the stream", Since: m.now()}}
	m.needs = []string{"sign the PR #12"}
	m.horizon = m.makeHorizon()
	m.draw()
	scr := screenH(buf.String(), w, h)
	for len(scr) > 0 && strings.TrimSpace(scr[len(scr)-1]) == "" {
		scr = scr[:len(scr)-1]
	}
	find := func(s string) int {
		for i, r := range scr {
			if strings.Contains(r, s) {
				return i
			}
		}
		return -1
	}
	job, top, bottom, hzn, need := find("stream-look"), find("╭"), find("╰"), find("next tide Mon 21:37"), find("⚑ needs you · sign the PR #12")
	n := len(scr)
	t.Logf("the drawn frame:\n%s", strings.Join(scr, "\n"))
	if job < 0 || !(job < top && top < bottom && bottom < hzn && hzn == n-2 && need == n-1) {
		t.Errorf("want live %d < box %d..%d < horizon %d (row %d) < needs %d (row %d, the last):\n%s",
			job, top, bottom, hzn, n-2, need, n-1, strings.Join(scr, "\n"))
	}
}
