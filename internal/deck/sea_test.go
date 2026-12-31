package deck

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/havluma/carrier/stream"
)

func TestSeaEventIsABlockWithWhoWhatAndResult(t *testing.T) {
	r := renderer{W: 60}
	rows := r.Block(spSea, "", time.Now(), time.Now(), seaParts(SeaEvent{
		Who: "Cruciblestad (#148, PR #149)", What: "pull request merged",
		Detail: "It is washed away when it is safe.\nChecks were green."})...)
	got := strip(strings.Join(rows, "\n"))
	for _, want := range []string{"Cruciblestad (#148, PR #149) · pull request merged", "It is washed away when it is safe.", "Checks were green."} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if !strings.Contains(strings.Join(rows, "\n"), "\x1b[38;5;245m"+stream.Bar) {
		t.Errorf("not in the sea's colour: %q", rows)
	}
	if got := seaParts(SeaEvent{Who: "friend Storefront"}); len(got) != 1 || got[0].Text != "friend Storefront" {
		t.Errorf("only a who: %+v", got)
	}
}

// The captain: nothing in the console is cut. What a vessel thinks over is always whole in its live
// block (no fold, no "… F1 more", no F1 switch), however many rows it takes: asserted on the
// whole drawn frame.
func TestLiveBlockThinksOverWhole(t *testing.T) {
	const w, h = 100, 60
	var buf bytes.Buffer
	m := New(Config{})
	m.attach(&buf, w)
	m.h = h
	m.start()
	m.live = []LiveItem{{Key: "a", Name: "gull", Vessel: true, What: "thinks over: " + strings.Repeat("tide ", 130) + "END-WHAT", Step: strings.Repeat("step ", 20) + "END-STEP", Since: time.Now()}}
	m.draw()
	scr := screenH(buf.String(), w, h)
	frame := strings.Join(scr, "\n")
	n := 0
	for _, r := range scr {
		if strings.Contains(r, "tide") {
			n++
		}
	}
	if n <= 5 || !strings.Contains(frame, "END-WHAT") || !strings.Contains(frame, "END-STEP") || strings.Count(frame, "tide") != 130 {
		t.Errorf("thinks over not whole (%d rows):\n%s", n, frame)
	}
	if strings.Contains(frame, "F1") || strings.Contains(strings.ReplaceAll(frame, "tell the harbor…", ""), "…") { // the box's own placeholder is not a cut
		t.Errorf("folded or cut:\n%s", frame)
	}
}

// A live row cuts nothing: what a vessel thinks over and its step wrap at the
// console's width, and what came of a deckhand is whole under its fold row.
func TestLiveRowsWrapAndCutNothing(t *testing.T) {
	r := renderer{W: 40}
	what := strings.Repeat("tide ", 60) + "END-WHAT"
	step := strings.Repeat("step ", 40) + "END-STEP"
	rows := liveRows(r, []LiveItem{{Name: "gull", Vessel: true, What: "thinks over: " + what, Step: step, Since: time.Now()}}, time.Now(), 0, false)
	got := strip(strings.Join(rows, "\n"))
	if len(rows) < 10 || !strings.Contains(got, "END-WHAT") || !strings.Contains(got, "END-STEP") || strings.Contains(got, "…") {
		t.Errorf("cut: %d rows\n%s", len(rows), got)
	}
	for _, row := range rows {
		if w := len([]rune(strip(row))); w > 40 {
			t.Errorf("a row of %d cells: %q", w, strip(row))
		}
	}
	fold := strip(strings.Join(foldRows("Ada", []LiveItem{{Name: "d1", Deckhand: true, Done: true, OK: true, Result: "landed\nthe second line"}})(r), "\n"))
	if !strings.Contains(fold, "landed") || !strings.Contains(fold, "the second line") {
		t.Errorf("fold: %q", fold)
	}
}

func TestTheSeaComesInTheStreamWhenPushed(t *testing.T) {
	var ch chan News
	x := newFixture(t, func(c *Config) { ch = pushes(c) })
	x.waitFor("tell the harbor")
	ch <- News{Event: &SeaEvent{At: time.Now(), Who: "Goldholm (#12, PR #13)", What: "checks are red", Detail: "https://example.test/pull/13"}}
	x.waitFor("https://example.test/pull/13")
	if v := strip(x.out.String()); !strings.Contains(v, "Goldholm (#12, PR #13) → Ada") {
		t.Errorf("no head in\n%s", v)
	}
	time.Sleep(60 * time.Millisecond)
	n := len(x.out.String())
	time.Sleep(200 * time.Millisecond)
	if got := len(x.out.String()); got != n {
		t.Errorf("%d bytes written while nothing changed: %q", got-n, x.out.String()[n:])
	}
	x.leave()
}

func TestLiveBlockIsInTheRegionAndFoldsOnceWhenDone(t *testing.T) {
	var ch chan News
	since := time.Now().Add(-5 * time.Minute)
	run := LiveItem{Key: "chore:stream-look", Deckhand: true, Name: "stream-look", What: "the look of the stream", Step: "writing the tests", Since: since}
	x := newFixture(t, func(c *Config) { ch = pushes(c) })
	x.waitFor("Wick landed at 13:58.") // the replay first: an older line that comes later prints the stream again
	ch <- News{State: &Sea{Live: []LiveItem{run}}}
	x.waitFor("now: writing the tests")
	x.waitFor("now 1 deckhand (stream-look)")
	if strings.Contains(strip(x.out.String()), "✓") {
		t.Error("folded before it was done")
	}
	done := run
	done.Done, done.OK, done.Took, done.Result = true, true, 5*time.Minute, "merged"
	ch <- News{State: &Sea{Live: []LiveItem{done}}}
	x.waitFor("✓")
	ch <- News{State: &Sea{Live: []LiveItem{done}}} // the same again (a link that came back): not shown again
	time.Sleep(60 * time.Millisecond)
	if n := strings.Count(strip(x.out.String()), "· merged"); n != 1 {
		t.Errorf("the fold was shown %d times:\n%s", n, strip(x.out.String()))
	}
	x.leave()
}

func TestLiveRowsFitTheShareOfTheScreen(t *testing.T) {
	r := renderer{W: 60}
	now := time.Now()
	var items []LiveItem
	for _, n := range []string{"a", "b", "c", "d", "e", "f"} {
		items = append(items, LiveItem{Name: n, What: "what", Step: "step", Since: now})
	}
	all := liveRows(r, items, now, 0, false)
	fit := liveRows(r, items, now, 20, false) // room for 7 rows
	if len(fit) == 0 || len(fit) > 7 || len(fit) >= len(all) {
		t.Errorf("all %d rows, fit %d", len(all), len(fit))
	}
	if one := liveRows(r, items[:1], now, 10, false); len(one) == 0 || len(one) > 3 {
		t.Errorf("one block alone in a small screen: %d rows", len(one))
	}
}

func TestHorizonSaysWhatRunsTheTideAndWhatWaits(t *testing.T) {
	m := New(Config{})
	m.attach(&buffer{}, 140)
	if h := m.makeHorizon(); h != "" {
		t.Errorf("nothing to say, got %q", h)
	}
	m.live = []LiveItem{
		{Deckhand: true, Name: "stream-look"},
		{Name: "Gullcove"}, {Name: "Wick"},
	}
	m.nextTide, m.waiting = "Thu 14:00", []string{"Wick"}
	h := strip(m.makeHorizon())
	for _, want := range []string{"now 1 deckhand (stream-look)", "2 islands (Gullcove, Wick)", "next tide Thu 14:00", "1 waits for you (Wick)"} {
		if !strings.Contains(h, want) {
			t.Errorf("missing %q in %q", want, h)
		}
	}
	m.attach(&buffer{}, 100)
	m.waiting = []string{"A", "B", "C"}
	m.tideVer, m.tideWaits = "0.9.9", "a key was pressed lately"
	h = strip(m.makeHorizon())
	if !strings.Contains(h, "3 wait for you") || !strings.Contains(h, "a new maren waits") || strings.Contains(h, "next tide") {
		t.Errorf("horizon %q", h)
	}
}

func TestNamesAreSaidShort(t *testing.T) {
	if got := names([]string{"a", "b", "c", "d", "e"}, 3); got != "a, b, c, +2" {
		t.Errorf("got %q", got)
	}
	if got := names([]string{"a"}, 3); got != "a" {
		t.Errorf("got %q", got)
	}
}

// What came while the harbor answers waits for the end of its turn.
func TestSeaNewsWaitsForTheEndOfTheHarborsTurn(t *testing.T) {
	var buf buffer
	m := New(Config{})
	m.attach(&buf, 100)
	m.turns = []*turn{{}}
	m.onNews([]News{{Event: &SeaEvent{Who: "Wick (#1)", What: "asks", Detail: "may I?"}}})
	if strings.Contains(strip(buf.String()), "may I?") {
		t.Fatal("shown while the harbor streams")
	}
	if h := strip(m.horizon); !strings.Contains(h, "the harbor answers") {
		t.Errorf("horizon %q", h)
	}
	m.turns = nil
	m.flushLate()
	if !strings.Contains(strip(buf.String()), "may I?") || len(m.lateEvents) != 0 {
		t.Errorf("not shown at the end of the turn:\n%s", strip(buf.String()))
	}
}

func TestTideBuiltIsNewsOnceAndNotAtStart(t *testing.T) {
	ready := "0.9.9"
	var buf buffer
	m := New(Config{TideReady: func() string { return ready }})
	m.attach(&buf, 100)
	m.tideVer = ready // waiting at start: not news
	m.tideNews()
	if strings.Contains(strip(buf.String()), "built") {
		t.Fatal("a tide waiting at start was news")
	}
	ready = ""
	m.tideNews()
	ready = "1.0.0"
	m.tideNews()
	m.tideNews()
	if n := strings.Count(strip(buf.String()), "a new maren is built: 1.0.0"); n != 1 {
		t.Errorf("shown %d times:\n%s", n, strip(buf.String()))
	}
}

// On a narrow screen the names and the tide go before what waits for the captain.
func TestHorizonKeepsWhatWaitsForPersonWhenNarrow(t *testing.T) {
	m := New(Config{})
	m.attach(&buffer{}, 72)
	m.live = []LiveItem{{Deckhand: true, Name: "merge-prs"}, {Name: "Gullcove"}}
	m.nextTide, m.waiting = "Thu 14:00", []string{"Wick"}
	h := strip(m.makeHorizon())
	if !strings.Contains(h, "1 waits for you (Wick)") || !strings.Contains(h, "now 1 deckhand") || strings.Contains(h, "next tide") {
		t.Errorf("horizon %q", h)
	}
}
