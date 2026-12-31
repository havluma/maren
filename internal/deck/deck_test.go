package deck

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/havluma/carrier/msg"
	"github.com/havluma/carrier/term"
)

// fixtureVoice is the fake harbor's voice of the fixture being made (a tweak may add to it).
var fixtureVoice string

// fakeAppend is the harbor through vessel append: the captain's line in its voice (its id: where it
// starts), then its answer as it streams (words) and its line to the captain that says re: <id>. A
// text that begins "take your time" is never answered, one that begins "slow" takes a moment.
func fakeAppend(voice string) func(string) (string, error) {
	var mu sync.Mutex
	say := func(m msg.Message, words bool) int64 {
		mu.Lock()
		defer mu.Unlock()
		st, _ := os.Stat(voice)
		var at int64
		if st != nil {
			at = st.Size()
		}
		if words {
			_ = msg.AppendWords(voice, time.Now(), m.From, m.About, m.Text)
		} else {
			_ = msg.AppendVoice(voice, time.Now(), m)
		}
		return at
	}
	return func(text string) (string, error) {
		id := fmt.Sprint(say(msg.Message{Kind: msg.Tell, From: "captain", To: "harbor", Text: text}, false))
		if strings.HasPrefix(text, "take your time") {
			return id, nil
		}
		go func() {
			if strings.HasPrefix(text, "slow") {
				time.Sleep(1500 * time.Millisecond)
			}
			say(msg.Message{From: "harbor", About: "turn", Text: "On it: " + text + "\n"}, true)
			say(msg.Message{Kind: msg.Tell, From: "harbor", To: "captain", About: "re: " + id, Text: "On it: " + text}, false)
		}()
		return id, nil
	}
}

// followWords pushes the harbor's lines with their ids as the fake writes them in voice (as
// vessel follow does).
func followWords(voice string) func(context.Context, func(News)) {
	return func(ctx context.Context, push func(News)) {
		var off int64
		for ctx.Err() == nil {
			b, _ := os.ReadFile(voice)
			for int64(len(b)) > off {
				n := strings.IndexByte(string(b[off:]), '\n')
				if n < 0 {
					break
				}
				if l, ok := msg.ParseVoice(string(b[off : off+int64(n)])); ok {
					push(News{Voice: &Voice{Vessel: "harbor", ID: fmt.Sprint(off), Line: l}})
				}
				off += int64(n) + 1
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
}

// ---- the pure parts: rows of the stream ----

// The captain's words in the harbor's voice are his block, as he typed them, headed "<person>  HH:MM".
func TestPersonsLineIsHisBlock(t *testing.T) {
	rows := strings.Join(voiceBlock(renderer{W: 100}, "Ada", msg.Voice{Time: time.Now(), Message: msg.Message{Kind: msg.Tell, From: "captain", To: "harbor", Text: "one"}}, "harbor", time.Now(), ""), "\n")
	if !strings.Contains(rows, "ada") || !strings.Contains(rows, "one") || strings.Contains(rows, "tell") {
		t.Errorf("rows: %q", rows)
	}
}

// The captain's words stand out: his head and a bar on each text row in the person colour, the text bold, never dim.
func TestPersonsWordsStandOut(t *testing.T) {
	for _, light := range []bool{false, true} {
		rows := voiceBlock(renderer{W: 100, Light: light}, "Ada", msg.Voice{Time: time.Now(), Message: msg.Message{Kind: msg.Tell, From: "captain", To: "harbor", Text: "ok, I have logged in"}}, "harbor", time.Now(), "")
		c := sgr("38", personHue[map[bool]int{false: 0, true: 1}[light]])
		if len(rows) < 3 || !strings.Contains(rows[1], c) || !strings.Contains(rows[2], c) || !strings.Contains(rows[2], "▌") {
			t.Errorf("light %v: no person colour (%s) or bar: %q", light, c, rows)
		}
		if text := rows[len(rows)-1]; strings.Contains(text, ";2m") || strings.Contains(text, "\x1b[2m") || !strings.Contains(text, "\x1b[1") {
			t.Errorf("light %v: text row dim or not bold: %q", light, text)
		}
	}
}

func TestMatches(t *testing.T) {
	got := matches([]string{"Cruciblestad", "Crux", "Goldholm", "crux", ""}, "cr")
	if strings.Join(got, ",") != "Crux,crux,Cruciblestad" {
		t.Errorf("matches = %q", got)
	}
}

// ---- the deck in its loop, with a fake terminal ----

type buffer struct {
	mu sync.Mutex
	b  strings.Builder
	n  int
}

func (b *buffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.n++
	return b.b.Write(p)
}

func (b *buffer) writes() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.n
}

func (b *buffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

// strip takes the escape sequences out of what was written.
var ansiRe = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]`)

func strip(s string) string {
	return strings.ReplaceAll(ansiRe.ReplaceAllString(s, ""), "\r\n", "\n")
}

type fixture struct {
	t    *testing.T
	m    *Model
	ev   chan term.Event
	out  *buffer
	done chan struct{}
	file string
}

var fakeNames = []string{"Cruciblestad", "Goldholm", "Wick"}

func newFixture(t *testing.T, tweak func(*Config)) *fixture { return newFixtureH(t, 0, tweak) }

// earlierToday is ago before now, but on now's day: a start does not replay an earlier
// day (probe.go), so in the first 2 hours after midnight the agos are squeezed into
// the part of today that has passed (in order, all before now).
func earlierToday(now time.Time, ago time.Duration) time.Time {
	y, mo, d := now.Date()
	since := now.Sub(time.Date(y, mo, d, 0, 0, 0, 0, now.Location()))
	if since >= 2*time.Hour {
		return now.Add(-ago)
	}
	return now.Add(-time.Duration(float64(ago) * float64(since) / float64(2*time.Hour)))
}

// newFixtureH is a fixture whose terminal is h rows high (0: the height is not known).
func newFixtureH(t *testing.T, h int, tweak func(*Config)) *fixture {
	t.Helper()
	t.Setenv(resumedEnv, "")
	f := filepath.Join(t.TempDir(), "voice.log")
	now := time.Now()
	_ = msg.AppendVoice(f, earlierToday(now, time.Hour), msg.Message{Kind: msg.Tell, From: "captain", To: "harbor", Text: "how is the tide today?"})
	_ = msg.AppendWords(f, earlierToday(now, time.Hour), "harbor", "turn", "thinking of the tide\n") // the past's words are not streamed again
	_ = msg.AppendVoice(f, earlierToday(now, 59*time.Minute), msg.Message{Kind: msg.Tell, From: "harbor", To: "captain", About: "re: 0", Text: "Quiet. Two islands are ready:\n- **Cruciblestad** has green checks and one question for you"})
	_ = msg.AppendVoice(f, earlierToday(now, 10*time.Minute), msg.Message{Kind: msg.Made, From: "harbor", Text: "Wick landed at 13:58."})
	fixtureVoice = f
	cfg := Config{Person: "Ada", Append: fakeAppend(f), Names: func() []string { return fakeNames }, Follow: followWords(f)}
	if tweak != nil {
		tweak(&cfg)
	}
	x := &fixture{t: t, m: New(cfg), ev: make(chan term.Event, 64), out: &buffer{}, done: make(chan struct{}), file: f}
	x.m.h = h
	go func() { x.m.run(x.ev, x.out, 100); close(x.done) }()
	t.Cleanup(func() {
		select {
		case <-x.done:
		default:
			x.ev <- term.Event{Type: term.ClosedEvent} // end the loop
			<-x.done
		}
	})
	return x
}

func (x *fixture) typeIn(s string) {
	for _, r := range s {
		x.ev <- term.Rune(r, 0)
	}
}

// send speaks: one Enter.
func (x *fixture) send() {
	x.ev <- term.Key(term.CodeEnter, 0)
}

func (x *fixture) leave() {
	x.t.Helper()
	// Ctrl+C keeps a typed text as a draft, or stops a turn, or (empty box, no turn) leaves
	deadline := time.After(10 * time.Second)
	for {
		select {
		case x.ev <- term.Rune('c', term.ModCtrl):
		case <-x.done:
			return
		}
		select {
		case <-x.done:
			return
		case <-time.After(30 * time.Millisecond):
		case <-deadline:
			x.t.Fatal("the deck did not end")
		}
	}
}

func (x *fixture) waitFor(what string) {
	x.t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for !strings.Contains(strip(x.out.String()), what) && !strings.Contains(onScreen(x.out.String()), what) {
		if time.Now().After(deadline) {
			x.t.Fatalf("never saw %q in\n%s", what, strip(x.out.String()))
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestStartShowsTheTalkAndTheBox(t *testing.T) {
	x := newFixture(t, nil)
	x.waitFor("Wick landed at 13:58.") // the harbor's last messages come by its follow
	x.waitFor("tell the harbor")
	x.typeIn("approve Cruciblestad")
	x.waitFor("⚓ › approve Cruciblestad")
	v := strip(x.out.String())
	for _, want := range []string{"how is the tide today?", "Cruciblestad has green checks", "Wick landed at 13:58.", "Enter speaks · Alt+Enter new line"} {
		if !strings.Contains(v, want) {
			t.Errorf("missing %q in\n%s", want, v)
		}
	}
	if strings.Contains(v, "thinking of the tide") {
		t.Error("the past's words pieces are streamed again")
	}
	if h := x.m.box.History(); len(h) != 1 || h[0] != "how is the tide today?" {
		t.Errorf("the box's history: %q", h)
	}
	if strings.Contains(v, "**") {
		t.Error("bold marks are shown as they are")
	}
	x.leave()
}

// Alt+Enter makes a new line, one Enter speaks, and a paste never sends (not
// even one that comes as a burst of Enters).
func TestAltEnterIsANewLineEnterSpeaks(t *testing.T) {
	x := newFixture(t, nil)
	x.typeIn("status")
	x.ev <- term.Key(term.CodeEnter, term.ModAlt)
	x.typeIn("please")
	x.ev <- term.Event{Type: term.PasteEvent, Text: "pasted\nlines"}
	x.waitFor("pasted")
	for i := 0; i < 3; i++ {
		burst := term.Key(term.CodeEnter, 0)
		burst.Burst = true
		x.ev <- burst
	}
	time.Sleep(50 * time.Millisecond)
	if strings.Contains(strip(x.out.String()), "On it") {
		t.Fatal("something was sent before Enter")
	}
	x.send()
	x.waitFor("On it: status") // the child gets the words as one argument
	x.leave()
	if got := x.m.box.History(); len(got) == 0 || !strings.HasPrefix(got[len(got)-1], "status\nplease") {
		t.Errorf("history = %q", got)
	}
}

func TestAskHarborAnswerComesInTheStream(t *testing.T) {
	x := newFixture(t, nil)
	x.typeIn("status please")
	x.send()
	x.waitFor("On it: status please")
	// the answer is in the stream once (its bar): the turn's own words are not read again from the
	// talk; the draft (look-6, never replaced) stays above it
	time.Sleep(50 * time.Millisecond)
	out := x.out.String()
	if i := strings.LastIndex(out, "\x1b[3J"); i >= 0 { // the answer took its words' place: the stream printed again
		out = out[i:]
	}
	if n := strings.Count(strip(out), "▌ On it: status please"); n != 1 {
		t.Errorf("the answer is shown %d times", n)
	}
	x.leave()
	if x.m.busy() {
		t.Error("the turn is still running")
	}
}

// Idle writes nothing: no timer redraws, nothing is polled.
func TestIdleWritesNothing(t *testing.T) {
	x := newFixture(t, nil)
	x.waitFor("tell the harbor")
	time.Sleep(50 * time.Millisecond)
	n := len(x.out.String())
	time.Sleep(300 * time.Millisecond)
	if got := len(x.out.String()); got != n {
		t.Errorf("%d bytes written while idle: %q", got-n, x.out.String()[n:])
	}
	x.leave()
}

// pushes is a Follow that pushes what the test sends, beside the fixture's own.
func pushes(c *Config) chan News {
	ch := make(chan News)
	before := c.Follow
	c.Follow = func(ctx context.Context, push func(News)) {
		if before != nil {
			go before(ctx, push)
		}
		for {
			select {
			case n := <-ch:
				push(n)
			case <-ctx.Done():
				return
			}
		}
	}
	return ch
}

// The harbor's words of its own come on its voice's stream, as written, with no timer.
func TestTheHarborsAnswerComesOnTheStream(t *testing.T) {
	var ch chan News
	x := newFixture(t, func(c *Config) { ch = pushes(c) })
	x.waitFor("tell the harbor")
	ch <- News{Voice: &Voice{Vessel: "harbor", ID: "9999", Line: msg.Voice{Time: time.Now(), Message: msg.Message{Kind: msg.Tell, From: "harbor", To: "captain", Text: "Gold landed at 14:02."}}}}
	x.waitFor("Gold landed at 14:02.")
	x.leave()
}

// The spinner runs only while the captain waits for an answer; Ctrl+C stops the wait.
func TestSpinnerOnlyWhileATurnRuns(t *testing.T) {
	x := newFixture(t, nil)
	x.waitFor("tell the harbor")
	if x.m.spinC() != nil {
		t.Error("a spinner ticks with no turn")
	}
	x.typeIn("take your time")
	x.send()
	x.waitFor("thinking… · Ctrl+C stops")
	n := len(x.out.String())
	time.Sleep(350 * time.Millisecond)
	if len(x.out.String()) == n {
		t.Error("the spinner does not move while the turn runs")
	}
	x.ev <- term.Rune('c', term.ModCtrl) // cancel
	x.waitFor("(no longer waiting")
	time.Sleep(100 * time.Millisecond)
	n = len(x.out.String())
	time.Sleep(350 * time.Millisecond)
	if len(x.out.String()) != n {
		t.Error("something is drawn after the turn ended")
	}
	x.leave()
}

func TestTabCompletesANameAndNamesAreReadWhenTyping(t *testing.T) {
	x := newFixture(t, nil)
	x.typeIn("approve cr")
	x.waitFor("Tab ›")
	x.ev <- term.Key(term.CodeTab, 0)
	x.waitFor("approve Cruciblestad")
	x.leave()
}

func TestBoxIsKeptAcrossARestart(t *testing.T) {
	drafts := filepath.Join(t.TempDir(), "box.json")
	x := newFixture(t, func(c *Config) { c.DraftsFile = drafts })
	x.typeIn("half a sentence")
	x.ev <- term.Rune('s', term.ModCtrl) // keep as a draft
	x.typeIn("and the box")
	x.waitFor("and the box")
	x.ev <- term.Event{Type: term.ClosedEvent}
	<-x.done
	x.m.Flush()
	again := New(Config{DraftsFile: drafts})
	if got := again.box.Value(); got != "and the box" {
		t.Errorf("box = %q", got)
	}
	if d := again.box.Drafts(); len(d) != 1 || d[0] != "half a sentence" {
		t.Errorf("drafts = %q", d)
	}
}

func TestOldDraftBecomesADraft(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "old.json")
	_ = os.WriteFile(old, []byte(`{"Text":"from the old composer","Mode":"say"}`), 0o600)
	m := New(Config{DraftsFile: filepath.Join(dir, "box.json"), OldDraftFile: old})
	if d := m.box.Drafts(); len(d) != 1 || d[0] != "from the old composer" {
		t.Errorf("drafts = %q", d)
	}
}

// ---- the tide: a ready tide swaps in at a quiet moment ----

func tideModel(ready, busy string) (*Model, *int) {
	applied := 0
	m := New(Config{
		TideReady: func() string { return ready },
		ApplyTide: func() error { applied++; return nil },
		Busy:      func() string { return busy },
		Quiet:     time.Minute,
	})
	m.attach(&buffer{}, 100)
	return m, &applied
}

func wait(t *testing.T, m *Model) error {
	t.Helper()
	select {
	case err := <-m.tideCh:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("no swap started")
		return nil
	}
}

func TestTideComesInAtAQuietMoment(t *testing.T) {
	m, applied := tideModel("0.9.9", "")
	m.lastKey = time.Now().Add(-2 * time.Minute)
	m.tideStart()
	err := wait(t, m)
	if *applied != 1 {
		t.Fatalf("applied %d times", *applied)
	}
	m.onTide(err)
	if !m.Restart() || !m.done {
		t.Errorf("restart=%v done=%v: want the deck to end and ask for a restart", m.Restart(), m.done)
	}
}

func TestTideWaits(t *testing.T) {
	waits := func(m *Model) bool {
		m.tideStart()
		select {
		case <-m.tideCh:
			return false
		case <-time.After(100 * time.Millisecond):
			return true
		}
	}
	m, _ := tideModel("0.9.9", "")
	if !waits(m) {
		t.Error("keys just now: the tide waits")
	}
	b, _ := tideModel("0.9.9", "an agent works")
	b.lastKey = time.Now().Add(-2 * time.Minute)
	if !waits(b) {
		t.Error("busy: the tide waits")
	}
	n, _ := tideModel("", "")
	n.lastKey = time.Now().Add(-2 * time.Minute)
	if !waits(n) {
		t.Error("no tide ready: nothing to do")
	}
}

func TestTideQuietIsThirtySecondsByDefault(t *testing.T) {
	m, _ := tideModel("0.9.9", "")
	m.cfg.Quiet = 0
	m.lastKey = time.Now().Add(-20 * time.Second)
	if m.tideWhy() == "" {
		t.Error("a key 20 s ago: the tide still waits")
	}
	m.lastKey = time.Now().Add(-31 * time.Second)
	if m.tideWhy() != "" {
		t.Error("no key for 31 s: the tide comes in")
	}
}

func TestTideWaitingIsLoggedOnce(t *testing.T) {
	var lines []string
	m, _ := tideModel("0.9.9", "")
	m.cfg.Log = func(s string) { lines = append(lines, s) }
	m.tideStart()
	m.tideStart() // the same reason is told once
	if len(lines) != 1 || !strings.Contains(lines[0], "key") {
		t.Errorf("log = %q: want one line saying a key was pressed lately", lines)
	}
	m.onTide(fmt.Errorf("boom"))
	if len(lines) != 2 || !strings.Contains(lines[1], "boom") {
		t.Errorf("log = %q: want the failure told", lines)
	}
}

// What the tide that just came in changed is shown at start.
func TestNoticeShowsWhatCameIn(t *testing.T) {
	x := newFixture(t, func(c *Config) {
		c.Notice = []string{"🌱 maren v1.2.3 is in", "  - first change"}
	})
	x.waitFor("maren v1.2.3 is in")
	x.waitFor("- first change")
	x.leave()
}

// Text in the box does not hold the tide back: it is written down before the
// swap and is in the box again after it.
func TestTideKeepsTheBox(t *testing.T) {
	drafts := filepath.Join(t.TempDir(), "box.json")
	m := New(Config{
		DraftsFile: drafts,
		TideReady:  func() string { return "0.9.9" },
		ApplyTide:  func() error { return nil },
		Quiet:      time.Minute,
	})
	m.attach(&buffer{}, 100)
	m.box.SetValue("half a sentence")
	m.lastKey = time.Now().Add(-2 * time.Minute)
	m.tideStart()
	if err := wait(t, m); err != nil {
		t.Fatal(err)
	}
	if got := New(Config{DraftsFile: drafts}).box.Value(); got != "half a sentence" {
		t.Errorf("the box after the swap is %q", got)
	}
}

func TestTideFailureIsNotRetriedAtOnce(t *testing.T) {
	m, applied := tideModel("0.9.9", "")
	m.lastKey = time.Now().Add(-2 * time.Minute)
	m.onTide(fmt.Errorf("boom"))
	if m.Restart() || m.done {
		t.Error("a failed tide must not restart")
	}
	m.tideStart()
	select {
	case <-m.tideCh:
		t.Error("a failed tide is tried again at once")
	case <-time.After(100 * time.Millisecond):
	}
	if *applied != 0 {
		t.Error("applied")
	}
}

// A wait for an answer ends when the harbor waits since after the words were sent, even
// when the answer line never came; words sent after it began to wait are still waited for.
func TestWaitEndsWhenTheHarborWaits(t *testing.T) {
	doneEvery = 10 * time.Millisecond
	t.Cleanup(func() { doneEvery = 3 * time.Second })
	since := time.Now()
	m := New(Config{HarborWaits: func() time.Time { return since }})
	m.attach(&buffer{}, 100)
	old, fresh := &turn{id: "1", at: since.Add(-time.Minute)}, &turn{id: "2", at: since.Add(time.Second)}
	m.turns = []*turn{old, fresh}
	select {
	case <-m.doneC():
	case <-time.After(2 * time.Second):
		t.Fatal("no look at the harbor")
	}
	m.doneLook()
	m.onHarborWaits(<-m.doneCh)
	if len(m.turns) != 1 || m.turns[0] != fresh {
		t.Errorf("turns %v: want only the one sent after the harbor began to wait", m.turns)
	}
}

// Ctrl+C shows what waited, but not again the captain's own words that came back while he waited.
func TestStopWaitingDoesNotPrintHisWordsAgain(t *testing.T) {
	m := New(Config{})
	b := &buffer{}
	m.attach(b, 100)
	m.turns = []*turn{{id: "7"}}
	m.sent["7"] = true
	m.lateVoices = []Voice{
		{Vessel: "harbor", ID: "7", Line: msg.Voice{Time: time.Now(), Message: msg.Message{Kind: msg.Tell, From: "captain", To: "harbor", Text: "already on screen"}}},
		{Vessel: "isle", Line: msg.Voice{Time: time.Now(), Message: msg.Message{Kind: msg.Tell, From: "isle", To: "captain", Text: "not seen yet"}}},
	}
	m.stopWaiting()
	if v := strip(b.String()); strings.Contains(v, "already on screen") || !strings.Contains(v, "not seen yet") {
		t.Errorf("after Ctrl+C:\n%s", v)
	}
}

// The look at a waiting tide comes while the loop turns often (the spinner ticks): its timer
// is not made anew each turn.
func TestTideLookFiresWhileTheLoopSpins(t *testing.T) {
	tideEvery = 50 * time.Millisecond
	t.Cleanup(func() { tideEvery = 5 * time.Second })
	m, _ := tideModel("0.9.9", "")
	m.tideVer = "0.9.9"
	end := time.After(2 * time.Second)
	for {
		select {
		case <-m.tideC():
			return
		case <-time.After(5 * time.Millisecond): // a spinner tick
		case <-end:
			t.Fatal("the tide was never looked at again")
		}
	}
}

// A deck that ends for a tide wipes its region and the next one does not show the talk again.
func TestTideDeckEndsWithRestartAndTheNextOneKnows(t *testing.T) {
	tideEvery = 10 * time.Millisecond
	t.Cleanup(func() { tideEvery = 5 * time.Second })
	x := newFixture(t, func(c *Config) {
		c.Quiet = time.Millisecond
		c.TideReady = func() string { return "0.9.9" }
		c.ApplyTide = func() error { return nil }
	})
	select {
	case <-x.done:
	case <-time.After(10 * time.Second):
		t.Fatal("the tide did not come in")
	}
	if !x.m.Restart() {
		t.Error("no restart")
	}
	if os.Getenv(resumedEnv) == "" {
		t.Error("the next deck is not told it is the same conversation")
	}
	next := New(Config{})
	b := &buffer{}
	next.attach(b, 100)
	next.start()
	if v := strip(b.String()); strings.Contains(v, "how is the tide today?") || !strings.Contains(v, "a new maren came in") {
		t.Errorf("the next deck shows:\n%s", v)
	}
}

// What the captain sends while the harbor answers does not wait: its own ask runs at once (the
// harbor's turn takes it between its steps), and its answer comes in the stream.
func TestSecondMessageDoesNotWait(t *testing.T) {
	x := newFixture(t, nil)
	x.typeIn("slow one")
	x.send()
	x.waitFor("thinking…")
	x.typeIn("quick two")
	x.send()
	x.waitFor("On it: quick two")
	if strings.Contains(strip(x.out.String()), "On it: slow one") {
		t.Error("the second waited for the first")
	}
	x.waitFor("On it: slow one")
	x.leave()
}

// The harbor's header says what started its turn: the captain, or a ping of his (by the answer's re: id).
func TestTheHarborsHeaderSaysWhoStartedItsTurn(t *testing.T) {
	var ch chan News
	x := newFixture(t, func(c *Config) { ch = pushes(c) })
	x.waitFor("tell the harbor")
	say := func(id string, m msg.Message) {
		ch <- News{Voice: &Voice{Vessel: "harbor", ID: id, Line: msg.Voice{Time: time.Now(), Message: m}}}
	}
	for _, c := range []struct{ id, text, want string }{{"10", "how is the sea", "→ Ada"}, {"20", "s13 ping: answer one word: alive", "· a ping"}} {
		say(c.id, msg.Message{Kind: msg.Tell, From: "captain", To: "harbor", Text: c.text})
		say(c.id+"1", msg.Message{Kind: msg.Words, From: "harbor", About: "turn · re: " + c.id, Text: "words " + c.id + "\n"})
		x.waitFor("words " + c.id)
		say(c.id+"2", msg.Message{Kind: msg.Tell, From: "harbor", To: "captain", About: "re: " + c.id, Text: "answer " + c.id})
		x.waitFor("answer " + c.id)
		time.Sleep(50 * time.Millisecond)
		if out := strip(x.out.String()); !strings.Contains(out, c.want) {
			t.Errorf("no %q in the header of turn %s: %q", c.want, c.id, out)
		}
	}
	x.leave()
}
