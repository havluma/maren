package deck

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

// The footer (hint, box, horizon, ⚑ needs) sits on the window's last rows always: drawn with
// tall live content and then with short live content in the same window, its rows are the same
// rows at the same indexes, the needs row the window's last; the stream is short, so blank rows
// go on top. The tall live content fills the window, so the box sat at the bottom before too.
func TestFooterStaysOnTheLastRowsWhenLiveShrinks(t *testing.T) {
	const w, h = 100, 24
	var buf bytes.Buffer
	m := New(Config{})
	m.attach(&buf, w)
	m.h = h
	m.start()
	m.nextTide = "Mon 21:37"
	m.needs = []string{"sign the PR #12"}
	m.horizon = m.makeHorizon()
	item := func(name string) LiveItem {
		return LiveItem{Key: name, Deckhand: true, Name: name, What: "the look of the stream", Step: "writing the tests", Since: m.now()}
	}
	m.live = nil
	for _, n := range []string{"one", "two", "three", "four", "five", "six", "seven", "eight"} {
		m.live = append(m.live, item("tall-"+n))
	}
	m.draw()
	tall := screenH(buf.String(), w, h)
	m.live = []LiveItem{item("tall-one")}
	m.draw()
	short := screenH(buf.String(), w, h)
	frame := func(scr []string) string { return strings.Join(scr, "\n") }
	top := -1
	for i, r := range tall {
		if strings.Contains(r, "╭") {
			top = i - 1 // the hint row over the box
		}
	}
	if top < 0 || !strings.Contains(tall[h-1], "⚑ needs you · sign the PR #12") || !strings.Contains(tall[h-2], "next tide Mon 21:37") {
		t.Errorf("tall frame: want the box, then the horizon and the needs as the window's last rows:\n%s", frame(tall))
	}
	for i := max(top, 0); i < h; i++ {
		if tall[i] != short[i] {
			t.Errorf("footer row %d moved or changed: tall %q, short %q", i, tall[i], short[i])
		}
	}
	if t.Failed() {
		t.Logf("tall frame:\n%s\nshort frame:\n%s", frame(tall), frame(short))
	}
	if n := strings.Count(frame(short), "tall-"); n != 1 {
		t.Errorf("short frame shows %d live items, want 1:\n%s", n, frame(short))
	}
	// the stream grows over the region: its rows sit right over the live block, blank rows on
	// top, the footer stays
	m.print(block(m.person(), spSea, "", m.now(), m.now(), part{Text: "STREAMROW one\nSTREAMROW two"}))
	m.draw()
	grown := screenH(buf.String(), w, h)
	for i := max(top, 0); i < h; i++ {
		if tall[i] != grown[i] {
			t.Errorf("after a print footer row %d moved or changed: %q, want %q", i, grown[i], tall[i])
		}
	}
	at := func(s string) int {
		return slices.IndexFunc(grown, func(r string) bool { return strings.Contains(r, s) })
	}
	if st, lv := at("STREAMROW two"), at("tall-one"); st < 0 || st+1 != lv || strings.TrimSpace(grown[0]) != "" {
		t.Errorf("want blank rows on top, the stream's last row %d right over the live block %d:\n%s", st, lv, frame(grown))
	}
}
