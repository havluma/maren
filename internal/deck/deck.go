// Package deck is maren's console: the harbor's talk as a stream of blocks
// above an input box, on the carrier (the terminal module: raw terminal, input
// box, spinner). No pages, no sessions, no pets, no lists: what needs the captain is
// the harbor's to say.
//
// The stream is ordinary scrolling output (the terminal keeps it and scrolls
// it with the mouse wheel; the deck keeps the rows too, so PgUp / PgDn,
// Ctrl+Home / Ctrl+End and End page back through it; carrier/scroll), the box
// and the line above it are a small region at the bottom that is drawn again
// only when a row changed. It is quiet when nothing happens: the
// loop sleeps in one select on the keys, the harbor's turn, what the server's
// streams push (Follow: the harbor's voice, the voices, the sea's journal, the state;
// see probe.go) and a few timers that exist only while there is something to
// wait for (a waiting tide, the clock of live blocks). Nothing is polled.
package deck

import (
	"cmp"
	"context"
	"encoding/json"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/havluma/carrier/input"
	"github.com/havluma/carrier/scroll"
	"github.com/havluma/carrier/spinner"
	"github.com/havluma/carrier/term"
	"github.com/havluma/carrier/width"
	"github.com/havluma/vessel"
)

// Config is what the deck takes from maren; cmd fills it, tests fake it.
type Config struct {
	// Person is the name the console shows for the one who speaks to the harbor (config.toml
	// person=); empty: "you".
	Person string
	Append func(text string) (id string, err error) // the captain's words to the harbor (vessel append): their id
	OnOar  func() bool                              // the harbor runs on the oar's loop: its spinner is the swell (asked once per turn)
	Light  bool                                     // a light terminal: the plain colours, not the bright ones
	// Follow follows the harbor's voice (its last messages, then each line with its id: vessel
	// follow), the vessels' voices, the sea's journal and the state until ctx ends, and pushes
	// each line as it is written (probe.go). nil: nothing comes (a test).
	Follow func(ctx context.Context, push func(News))
	// Last is how many lines older than its start a console shows, of all the harbors
	// together (each follow gives its own last ones; 0: all).
	Last int

	// HarborPerson is the harbor's [vessel] person (vessel.Manifest.PersonName): the name its
	// act-on lines give after "⌛"; empty: vessel.DefaultPerson.
	HarborPerson string

	// The tide: a new maren waits when TideReady says its version; at a quiet
	// moment (no key for Quiet, Busy says ""; a turn that runs and text in the box do not hold it:
	// the console after goes on from the last line ids, HandFile) ApplyTide
	// swaps it in and the deck ends with Restart() true, to start again as it.
	// What is in the box then is kept (Flush) and is there again after.
	TideReady func() string
	ApplyTide func() error
	Busy      func() string // why now is not a quiet moment ("" = quiet)
	Quiet     time.Duration // no keys for this long first (default 30 s)
	Log       func(string)  // the console's own log: why a tide waits, a swap that failed
	Notice    []string      // shown at start after a tide (what came in)
	HandFile  string        // a tide hands over each harbor's last line id here ("": none)

	// HarborWaits says since when the harbor waits (its run/state says waits; zero: it is in
	// a turn, or not known). A wait for an answer to words sent before then ends: the harbor
	// is done even when its answer line never came. nil: waits end by their answer only.
	HarborWaits func() time.Time

	// The input box: Tab completes Names (islands, deckhands, repos; read in the
	// background when you start typing, not on a timer), Copy and
	// Paste use the clipboard (Paste: its text, or the path of a screenshot), the
	// box and the drafts put aside are kept in DraftsFile; the old composer's
	// kept draft (OldDraftFile) becomes a draft the first time.
	Names        func() []string
	Copy         func(string) error
	Paste        func() (string, error)
	DraftsFile   string
	OldDraftFile string
	ViewFile     string // the view F2 chose (view.go), kept across restarts and tides

	// Trace is a file for the timing trace (see trace.go): what a key costs and
	// what else the loop does. "" = none.
	Trace string

	// Meter is the file for the always-on timing of typing (see meter.go): once a
	// minute one line (count, p50, p95, max, slowest stage) when something was
	// typed. MeterEvery is that minute (tests make it short). "" = none.
	Meter      string
	MeterEvery time.Duration

	// ReflowLog is the file for the always-on line of every full redraw (F2, F3) and
	// every resize event (see redraw in meter.go). "" = none.
	ReflowLog string
}

// resumedEnv tells the deck that comes in after a tide that it is the same
// conversation: the stream is on the screen already.
const resumedEnv = "MAREN_DECK_RESUMED"

// Model is the deck.
type Model struct {
	cfg Config
	r   renderer
	box *input.Box

	pane   scroll.Pane // the rows of the stream, and where the captain looks
	chunks []kept      // what was said, to wrap again for another view or width (F2, F3)
	view   int         // which of views is shown (F2)
	full   bool        // F3: the column is the whole terminal width, no margin
	oldN   int         // the lines older than the start shown (at most Last)
	region *term.Region
	out    *batch   // the region's writer: holds a shrink and the draw after it for one write
	foot   []string // the region's rows as last drawn
	w      int
	h      int // the terminal's height (0: not known)

	names     []string // for Tab: islands, deckhands, repos
	namesAt   time.Time
	namesBusy bool
	namesCh   chan []string

	saved    input.Saved         // the box file as written
	saveT    *time.Timer         // a save is waiting (the box changed)
	started  time.Time           // words pieces older than this are history: not streamed again
	resumed  bool                // a tide swapped: the harbors' lines before started are on the screen
	lastID   map[string]string   // each harbor's last line id taken (handed over at a tide)
	hand     map[string]string   // the ids the console before took last ("": met, what follows is new)
	oldVs    []Voice             // a resumed deck's lines from before (on the screen; all held up to maxChunks, for a view switch or resize)
	open     speaker             // whose block is open at the bottom of the stream (0: none)
	turns    []*turn             // the captain's messages the harbor answers now
	tch      chan appended       // the appends that came back
	sent     map[string]bool     // the ids of what the captain sent from this console (shown as he typed it)
	answered map[string]bool     // the ids the harbor answered (re:)
	personID map[string]string   // the captain's line ids -> "a ping" (the harbor's header says it)
	youSaid  []string            // what the captain said, oldest first: the box's history
	words    map[wordsKey]string // what came of a vessel's words since their last whole line
	wordsAt  wordsKey            // whose words the open block has (while printed == wordsN)
	wordsN   int
	printed  int    // the chunks printed so far
	lastText string // the text of the last voice block printed (while printed == lastN): a draft repeating it is folded
	lastN    int
	draft    struct { // the draft block printed last (while printed == n), whose and its whole text: a report repeating it shows its head only
		vessel, text string
		n            int
	}
	spin     *spinner.Spinner
	quitting bool

	// the sea (sea.go): what runs now, the horizon line, news that waited for a turn
	live       []LiveItem
	waiting    []string
	nextTide   string
	needs      []string // what needs the captain (needs.go), pinned above the box
	tideVer    string   // the new maren that waits ("" none)
	horizon    string
	folded     map[string]bool
	lateEvents []SeaEvent
	lateFolds  []LiveItem
	lateVoices []Voice

	lastKey   time.Time   // the last key (the tide waits for quiet)
	tideAt    time.Time   // a failed tide is not tried again at once
	tideBusy  bool        // a swap is running
	tideWaits string      // why the waiting tide waits (logged when it changes)
	tideT     *time.Timer // the next look at a waiting tide (tideC)
	tideCh    chan error
	restart   bool // the tide came in: start again as the new maren
	done      bool

	// The look at a waiting tide reads off the loop (probe.go); the loop only applies it.
	probeCh chan *tideProbe
	probing bool
	// The look at whether the harbor is done (harbor.go): while the captain waits, every doneEvery.
	doneT    *time.Timer
	doneCh   chan time.Time
	doneLate bool // a look runs

	saveCh chan saveDone // a save of the box that runs off the loop is done
	saveMu sync.Mutex    // one write of the box file at a time
	saving bool

	trace *tracer // the timing trace, nil when off
	meter *meter  // the always-on timing of typing, nil without Config.Meter

	oldW, oldH int // the size at the last full redraw (0: none yet), for ReflowLog

	// the rows around the box (live blocks over it, horizon and needs under it) are made again only when they changed
	aboveLive []LiveItem
	aboveRows []string
	belowRows []string
	aboveW    int
	aboveH    int
	aboveSec  int64
	aboveHzn  string
	aboveNeed []string

	now   func() time.Time
	drawn int      // times the region was asked to draw (a test counts them)
	pend  []string // rows printed in this pass, written by flush in one Region.Print
}

type saveDone struct {
	s   input.Saved
	err error
}

// person is the name shown in the heads for the one who speaks to the harbor.
func (m *Model) person() string {
	if m.cfg.Person == "" {
		return "you"
	}
	return m.cfg.Person
}

// New makes the deck: the box and the drafts come back from DraftsFile.
func New(cfg Config) *Model {
	cfg.Person = strings.TrimSpace(cfg.Person)
	cfg.HarborPerson = cmp.Or(strings.TrimSpace(cfg.HarborPerson), vessel.DefaultPerson)
	actPerson = cfg.HarborPerson
	m := &Model{cfg: cfg, box: input.NewBox(), w: 80, lastKey: time.Now(), now: time.Now,
		namesCh: make(chan []string, 1), tch: make(chan appended, 16), sent: map[string]bool{}, answered: map[string]bool{}, words: map[wordsKey]string{}, tideCh: make(chan error, 1), spin: spinner.New(spinner.Sea),
		probeCh: make(chan *tideProbe, 1), doneCh: make(chan time.Time, 1), saveCh: make(chan saveDone, 1), trace: newTracer(cfg.Trace), meter: newMeter(cfg.Meter, cfg.MeterEvery)}
	m.r = renderer{W: m.w, Light: cfg.Light}
	b := m.box
	b.Prompt = term.Paint("⚓ › ", term.Bold+";"+term.Cyan)
	b.Placeholder = "tell the harbor…"
	b.BusyText = "thinking… · Ctrl+C stops · what you send now is answered beside it"
	b.Complete = func(prefix string) []string { return matches(m.names, prefix) }
	b.Copy = func(s string) error {
		if m.cfg.Copy == nil {
			return errNoClipboard
		}
		return m.cfg.Copy(s)
	}
	b.Paste = func() (string, error) {
		if m.cfg.Paste == nil {
			return "", errNoClipboard
		}
		return m.cfg.Paste()
	}
	m.loadStore()
	m.loadView()
	return m
}

type simpleErr string

func (e simpleErr) Error() string { return string(e) }

const errNoClipboard = simpleErr("no clipboard here")

// Run opens the terminal and runs the deck until the user leaves or a tide
// swaps. The terminal is given back whatever happens.
func (m *Model) Run() error {
	t, err := term.Open()
	if err != nil {
		return err
	}
	defer t.Close()
	w, h := t.Size()
	m.h = h
	m.run(t.Events(), t, w)
	return nil
}

// run is the loop: it draws what changed, then sleeps until something
// happens. events are the terminal's keys and resizes, out is where the
// region is drawn.
func (m *Model) run(events <-chan term.Event, out io.Writer, w int) {
	m.attach(out, w)
	m.start()
	news := make(chan News, 64)
	if m.cfg.Follow != nil {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go m.cfg.Follow(ctx, func(n News) {
			select {
			case news <- n:
			case <-ctx.Done():
			}
		})
	}
	if m.trace != nil {
		stop := make(chan struct{})
		defer close(stop)
		events = m.trace.stamp(events, stop)
	}
	if m.meter != nil {
		stop := make(chan struct{})
		done := make(chan struct{})
		go func() { m.meter.run(stop); close(done) }()
		defer func() { close(stop); <-done }()
		events = m.meter.stamp(events, stop)
	}
	for !m.done {
		m.timed("draw", m.draw)
		// Keys have a lane of their own: one that is waiting is taken before
		// anything else, whatever else is ready (a select picks at random).
		select {
		case e := <-events:
			m.onKey(e)
			continue
		default:
		}
		select {
		case e := <-events:
			m.onKey(e)
		case d := <-m.tch:
			m.timed("turn", func() { m.onAppended(d) })
		case <-m.spinC():
			m.timed("spin", func() {
				m.spin.Tick()
				m.box.Spin = m.spin.Frame()
			})
		case <-m.saveC():
			m.timed("save", func() {
				m.saveT = nil
				m.saveAsync()
			})
		case d := <-m.saveCh:
			m.saving = false
			if d.err == nil {
				m.saved = d.s
			}
		case n := <-m.namesCh:
			m.timed("names", func() {
				m.names, m.namesAt, m.namesBusy = n, m.now(), false
				if m.box.Value() != "" {
					m.box.Insert("") // the names for what is typed now
				}
			})
		case err := <-m.tideCh:
			m.timed("tide", func() { m.onTide(err) })
		case p := <-m.probeCh:
			m.timed("tide look", func() { m.onTideProbe(p) })
		case n := <-news:
			m.timed("push", func() {
				ns := []News{n}
				for more := true; more; { // what came together is one print
					select {
					case n := <-news:
						ns = append(ns, n)
					default:
						more = false
					}
				}
				m.onNews(ns)
			})
		case <-m.tideC():
			m.tideT = nil
			m.timed("tide look", m.tideLook)
		case <-m.doneC():
			m.doneT = nil
			m.doneLook()
		case since := <-m.doneCh:
			m.onHarborWaits(since)
		case <-m.clockC(): // drawn again at the top of the loop
		}
	}
	m.stop()
}

// onKey handles a key and draws the box at once; with the trace on, it notes
// what the key cost from the moment it was read.
func (m *Model) onKey(e term.Event) {
	if m.trace == nil && m.meter == nil {
		m.onEvent(e)
		m.draw()
		return
	}
	var arrived, marrived time.Time
	if m.trace != nil {
		arrived = m.trace.arrival()
	}
	isKey := e.Type == term.KeyEvent
	if m.meter != nil && isKey {
		marrived = m.meter.arrival()
		m.meter.wrote.Store(0)
		m.meter.wroteBytes.Store(0)
	}
	t0 := time.Now()
	m.onEvent(e)
	m.draw()
	t1 := time.Now()
	if m.trace != nil {
		m.trace.typed(arrived, t0, t1)
		m.trace.work("key", t0, t1)
	}
	if m.meter != nil && isKey {
		m.meter.typed(marrived, t0, t1)
	}
}

// attach says where the region is drawn and how wide the terminal is.
func (m *Model) attach(out io.Writer, w int) {
	m.w, m.r.W = w, w
	if m.meter != nil {
		out = timedWriter{out, m.meter}
	}
	m.out = &batch{w: out}
	m.region = term.NewRegion(m.out, w)
}

// batch writes through to w, or while on keeps what it is given for one write (send).
type batch struct {
	w   io.Writer
	buf []byte
	on  bool
}

func (b *batch) Write(p []byte) (int, error) {
	if b.on {
		b.buf = append(b.buf, p...)
		return len(p), nil
	}
	return b.w.Write(p)
}

// send writes what was kept, in one write, and writes through again.
func (b *batch) send() {
	b.on = false
	if len(b.buf) > 0 {
		_, _ = b.w.Write(b.buf)
	}
	b.buf = nil
}

// start begins the stream (the harbor's last messages come by Follow) and looks for the
// names Tab completes.
func (m *Model) start() {
	m.started = m.now()
	if os.Getenv(resumedEnv) != "" { // a tide swapped: the stream is on the screen already
		_ = os.Unsetenv(resumedEnv)
		m.resumed = true
		if len(m.cfg.Notice) == 0 {
			m.print(block(m.person(), spSea, "", m.now(), m.now(), part{Text: "a new maren came in"}))
		}
		if b, err := os.ReadFile(m.cfg.HandFile); err == nil {
			_ = json.Unmarshal(b, &m.hand)
		}
	}
	// a stale one is no tide's
	_ = os.Remove(m.cfg.HandFile)
	if !m.resumed && m.region != nil && m.h > 1 { // the stream starts at the window's bottom, blank rows over it
		m.region.Print(strings.Repeat("\n", m.h-1))
	}
	if len(m.cfg.Notice) > 0 { // what the tide that just came in changed
		m.print(block(m.person(), spSea, "", m.now(), m.now(), part{Text: strings.Join(m.cfg.Notice, "\n")}))
	}
	if m.cfg.TideReady != nil {
		m.tideVer = m.cfg.TideReady() // one that waits already is not news
	}
	m.horizon = m.makeHorizon()
	m.lookNames()
	m.flush()
	m.logReflow("start h=%d w=%d resumed=%t hand=%q", m.h, m.w, m.resumed, m.hand["harbor"])
}

// stop leaves the region on the screen (or wipes it when a tide swaps: the new
// deck draws its own right there) and writes down what is in the box.
func (m *Model) stop() {
	if m.trace != nil {
		defer m.trace.close()
	}
	m.saveStore()
	if m.restart {
		pend, late := len(m.pend), len(m.lateVoices)+len(m.lateEvents)+len(m.lateFolds)
		m.flushLate() // what waited for the turn: its ids are handed over as drawn
		_ = os.Setenv(resumedEnv, "1")
		if b, err := json.Marshal(m.lastID); err == nil && m.cfg.HandFile != "" {
			_ = os.WriteFile(m.cfg.HandFile, b, 0o600) // the console after goes on after these ids
		}
		// why text vanishes at a tide: what the region held when it was wiped
		m.logReflow("stop panel=%d h=%d w=%d pend=%d late=%d", m.region.Rows(), m.h, m.w, pend, late)
		m.region.Clear()
		return
	}
	m.flush()
	m.region.Close()
}

// draw makes the region show the live blocks, the hint row and the box, then
// the horizon and the needs as the last rows (rows that did not change are not
// written). The footer sits on the window's last rows always: the start puts
// the region at the window's bottom, and when the region gets fewer rows the
// screen over it moves down (blank rows come in on top), so it keeps its bottom.
func (m *Model) draw() {
	lines, row, col := m.boxLines()
	live, below := m.above() // the live blocks over the box; the horizon and needs under it
	m.flush()
	m.drawn++
	// the live rows, or while the captain looks back the stream's rows held
	all := append(append(live, lines...), below...)
	if k := len(m.foot) - len(all); k > 0 && m.region.Rows() == len(m.foot) && !m.pane.Scrolled() {
		m.out.on = true                        // the shrink and the move in one write: the footer never shows risen
		m.region.Draw(all, row+len(live), col) // the region with fewer rows, its bottom risen by k
		// save the cursor, insert k blank rows at the window's top (all under them moves down,
		// the k blank rows under the region go out at the bottom), back to the cursor, k lower
		n := strconv.Itoa(k)
		_, _ = m.out.Write([]byte("\x1b7\x1b[H\x1b[" + n + "L\x1b8\x1b[" + n + "B"))
	}
	m.foot = all
	m.pane.Show(m.region, all, row+len(live), col, m.h)
	m.out.send()
}

// boxLines are the hint row and the box, in the messages' column (look-10), and where the
// cursor is in them.
func (m *Model) boxLines() ([]string, int, int) {
	cw, pad := m.column(m.w)
	lines, row, col := m.box.Lines(cw - 7) // room for "│  " and "  │", the frame one short of the column like the rows were
	if len(lines) < 2 {
		return lines, row, col + len(pad)
	}
	bw := cw - 7
	for _, l := range lines[1:] {
		bw = max(bw, width.String(l))
	}
	edge := "\x1b[" + styles(40, m.r.Light).fg(personHue) + "m" // the frame in the captain's blue (his box, 16:08); no background
	rule := func(l, r string) string { return pad + edge + l + strings.Repeat("─", bw+4) + r + "\x1b[0m" }
	side := func(l string) string {
		return pad + edge + "│\x1b[0m  " + l + strings.Repeat(" ", bw-width.String(l)) + "  " + edge + "│\x1b[0m"
	}
	out := []string{pad + lines[0], rule("╭", "╮"), side("")} // a blank row of padding inside the frame
	for _, l := range lines[1:] {
		out = append(out, side(l))
	}
	out = append(out, side(""), rule("╰", "╯"))
	if row >= 1 {
		row += 2 // the top edge and the blank row
	}
	return out, row, col + len(pad) + 3
}

// print puts a chunk in the stream, above the region. The chunk is kept, so
// it can be wrapped again when the terminal gets another width.
func (m *Model) print(c chunk) { m.printKind(c, kPerson) }

// flush writes the rows that arrived in this pass in ONE Region.Print: each print wipes and
// repaints the whole live region, so a burst of arrivals flickered (waits while the captain looks back).
func (m *Model) flush() {
	if len(m.pend) > 0 && m.region != nil {
		m.region.Print(strings.Join(m.pend, "\n"))
	}
	m.pend = nil
}

// printKind prints a chunk of kind k (shown only when the view shows k).
func (m *Model) printKind(c chunk, k kind) {
	if rows := m.keep(c, k); len(rows) > 0 {
		m.pend = append(m.pend, rows...) // written by flush, once per pass
	}
}

// lastOld sorts a start's replayed lines (older than the start) by time, first, once, before
// they are drawn, and keeps only the start's last Last of them; live lines keep their arrival
// order (look-9: every line is appended, nothing shown is printed again).
func (m *Model) lastOld(vs []Voice) []Voice {
	key := func(x Voice) time.Time {
		if t := x.Line.Time; !t.IsZero() && t.Before(m.started) {
			return t
		}
		return m.started
	}
	vs = slices.Clone(vs)
	slices.SortStableFunc(vs, func(a, b Voice) int { return key(a).Compare(key(b)) })
	old := 0
	for old < len(vs) && key(vs[old]).Before(m.started) {
		old++
	}
	if n := old - max(m.cfg.Last-m.oldN, 0); m.cfg.Last > 0 && n > 0 {
		vs, old = vs[n:], old-n
	}
	m.oldN += old
	return vs
}

// keep puts a chunk in the kept stream (and in the pane, which PgUp reaches);
// it says the rows the chunk makes now (none when the view hides its kind).
func (m *Model) keep(c chunk, k kind) []string {
	rows := m.rows(c)
	if len(rows) == 0 {
		return nil
	}
	m.printed++
	m.chunks = append(m.chunks, kept{c, k})
	if n := len(m.chunks); n > maxChunks {
		m.chunks = append([]kept(nil), m.chunks[n-maxChunks*3/4:]...)
	}
	if !m.shows(k) {
		return nil
	}
	m.pane.Add(strings.Split(strings.Join(rows, "\n"), "\n"))
	return rows
}

// colW is the widest the conversation is drawn (its renderer's width: 110 columns and the
// free last one); on a wider terminal the column is centred, its margins equal (look-7).
const colW = 111

// rows are c's rows in the conversation's column: on a wider terminal, behind the left margin.
func (m *Model) rows(c chunk) []string {
	r, pad := m.colR()
	return gutter(c(r), r.W, pad, m.headBg)
}

// gutter lays rows in a column w wide behind the margin pad. A head the rows marked (mark) gets
// band's band; a head row gut coded moves into the margin (look1), right-aligned 2 columns
// before the column, on the row of its block's first text (or a box's top border), when the
// margin holds it and 2 more: else (a narrow terminal, F3) it stays a row of its own.
func gutter(in []string, w int, pad string, band func(row, t string, w int) string) []string {
	var rows []string
	beside := "" // a head in the margin, for the next row
	for _, row := range in {
		for _, l := range strings.Split(row, "\n") {
			t, marked := strings.CutPrefix(l, "\x00")
			if marked {
				t, l, _ = strings.Cut(t, "\x00")
			}
			if g, ok := strings.CutPrefix(l, "\x01"); ok {
				p := strings.SplitN(g, "\x01", 3) // the head, its row when it is in the margin, its row when not
				l = p[2]
				if h := width.String(p[0]); len(pad) >= h+2 {
					if marked {
						p[0] = band(p[0], t, h)
					}
					beside, l, marked = strings.Repeat(" ", len(pad)-2-h)+p[0]+"  ", p[1], false
					if l == "" {
						continue
					}
				}
			}
			if marked { // its band over the column
				l = band(l, t, w)
			}
			if beside != "" {
				l, beside = beside+l, ""
			} else if l != "" {
				l = pad + l
			}
			rows = append(rows, l)
		}
	}
	if beside != "" { // a head with no text after it
		rows = append(rows, beside)
	}
	return rows
}

// colR is the renderer of the column and its left margin (look-13: the jobs, the horizon).
func (m *Model) colR() (renderer, string) {
	r, pad := m.r, ""
	r.W, pad = m.column(m.r.W)
	return r, pad
}

// column is the conversation's width and its left margin on a terminal w wide (look-7):
// the messages and the input box under them (look-10) are drawn in it.
func (m *Model) column(w int) (int, string) { return column(w, m.full) }

// column is the conversation's width and its left margin on a terminal w wide, full: the whole width.
func column(w int, full bool) (int, string) {
	if w <= colW || full {
		return w, ""
	}
	return colW, strings.Repeat(" ", (w-colW+1)/2)
}

// maxChunks is how many chunks are kept to be wrapped again (a chunk is at
// least a row; the pane keeps 20000 rows).
const maxChunks = 20000

// restream makes every chunk's rows again for the current width, and puts them
// in the pane in place of the old ones; it gives them as text.
func (m *Model) restream() string {
	var rows []string
	for _, x := range m.oldVs { // from before the tide, first
		if m.shows(voiceKind(x)) {
			rows = append(rows, strings.Split(strings.Join(m.rows(m.voiceChunk(x, m.now())), "\n"), "\n")...)
		}
	}
	for _, c := range m.chunks {
		if !m.shows(c.k) {
			continue
		}
		for _, r := range m.rows(c.c) {
			rows = append(rows, strings.Split(r, "\n")...)
		}
	}
	m.pane.Reset(rows)
	return strings.Join(rows, "\n")
}

// say puts a new block in the stream.
func (m *Model) say(sp speaker, parts ...part) {
	m.print(block(m.person(), sp, "", m.now(), m.now(), parts...))
	m.open = sp
}

func (m *Model) onEvent(e term.Event) {
	switch e.Type {
	case term.ResizeEvent:
		// append-only: the rows written stay as they are (≤ colW wide, they fit a wider
		// window); only the footer is drawn again for the new size, by the loop's draw
		m.logReflow("resize w=%d h=%d no reflow", e.W, e.H)
		if m.oldW == 0 {
			m.oldW, m.oldH = m.w, m.h // the size the screen has now, for the next full redraw's log
		}
		m.w, m.r.W, m.h = e.W, e.W, e.H
		m.pane.Bottom() // the rows kept were made for the old width
		m.horizon = m.makeHorizon()
		m.region.SetWidth(e.W)
		return
	case term.MouseEvent: // the wheel, while the stream is held
		m.lastKey = m.now()
		m.pane.Wheel(e)
		return
	case term.ClosedEvent:
		m.quitting, m.done = true, true
		return
	}
	m.lastKey = m.now()
	if e.String() == "f2" { // the next view (the box has no F2)
		m.nextView()
		return
	}
	if e.String() == "f3" { // the middle column or the full width
		m.toggleWidth()
		return
	}
	act, text := m.box.Handle(e)
	switch act {
	case input.Send:
		m.pane.Bottom() // what the captain says is at the live end
		m.send(text)
	case input.ScrollUp, input.ScrollDown, input.ScrollTop, input.ScrollBottom:
		m.pane.Do(act)
	case input.Cancel:
		m.stopWaiting()
	case input.Quit:
		m.quitting, m.done = true, true
	}
	m.afterKey()
}

// afterKey keeps the box soon after it changed (a key never waits for the
// disk) and looks for fresh names when you type.
func (m *Model) afterKey() {
	if m.cfg.DraftsFile != "" && m.box.Changed() && m.saveT == nil {
		m.saveT = time.NewTimer(600 * time.Millisecond)
	}
	m.lookNames()
}

func (m *Model) saveC() <-chan time.Time {
	if m.saveT == nil {
		return nil
	}
	return m.saveT.C
}

func (m *Model) spinC() <-chan time.Time {
	if !m.busy() {
		return nil
	}
	return m.spin.C()
}

// send gives the line to the harbor: a new turn, beside those that run (a
// thread of its own, never queued).
func (m *Model) send(text string) {
	if text == "quit" || text == "exit" {
		m.quitting, m.done = true, true
		return
	}
	m.saveStore() // the box is empty now
	at, who := m.now(), m.person()
	m.print(func(r renderer) []string { return liveWords(r, who, at, at, text) })
	m.open = spPerson
	m.remember(text)
	m.ask(text)
}

const namesFresh = time.Minute

// lookNames looks for the names Tab completes, off the loop (it may ask git
// and friends), when there are none or they are a minute old.
func (m *Model) lookNames() {
	if m.cfg.Names == nil || m.namesBusy || (!m.namesAt.IsZero() && m.now().Sub(m.namesAt) < namesFresh) {
		return
	}
	m.namesBusy = true
	names := m.cfg.Names
	go func() { m.namesCh <- names() }()
}

// tideNews says in the stream that a new maren is built and waits (once for
// each version): the swap itself is said by the deck that comes in.
func (m *Model) tideNews() {
	if m.cfg.TideReady == nil {
		return
	}
	m.tideNewsFor(m.cfg.TideReady())
	m.flush()
}

func (m *Model) tideNewsFor(ver string) {
	if m.cfg.TideReady == nil || ver == m.tideVer {
		return
	}
	m.tideVer = ver
	if ver == "" || m.busy() {
		return
	}
	m.print(block(m.person(), spSea, "", m.now(), m.now(),
		part{Text: "tide · a new maren is built: " + ver, Style: "1"},
		part{Text: "It swaps in at a quiet moment: when you have not typed for a while, even while the harbor answers. What is in the box stays, and the talk above stays on the screen."}))
	m.open = 0
}

// remember puts what the captain said in the box's history (Up brings it back), at most 200.
func (m *Model) remember(text string) {
	if n := len(m.youSaid); n > 0 && m.youSaid[n-1] == text {
		return
	}
	if m.youSaid = append(m.youSaid, text); len(m.youSaid) > 200 {
		m.youSaid = m.youSaid[len(m.youSaid)-200:]
	}
	m.box.SetHistory(m.youSaid)
}

// tideWhy says why a waiting tide does not swap in yet ("" = now is the
// moment, "none" = no tide waits): the deck is quiet whenever the captain is not
// speaking. No harbor turn runs (here, or Busy) and no key was pressed for
// Quiet. Text in the box does not hold the tide: the box is saved before the
// swap and is back after it.
func (m *Model) tideWhy() string { return m.tideWhyFor(m.cfg.TideReady, m.cfg.Busy) }

func (m *Model) tideWhyFor(ready, busy func() string) string {
	if m.cfg.TideReady == nil || m.cfg.ApplyTide == nil || m.tideBusy {
		return "none"
	}
	if m.pane.Scrolled() {
		return "you look back in the stream"
	}
	quiet := m.cfg.Quiet
	if quiet <= 0 {
		quiet = 30 * time.Second
	}
	if m.now().Sub(m.lastKey) < quiet {
		return "a key was pressed lately"
	}
	if m.now().Sub(m.tideAt) < 10*time.Minute {
		return "the last swap failed"
	}
	if ready() == "" {
		return "none"
	}
	if busy != nil {
		if why := busy(); why != "" {
			return why
		}
	}
	return ""
}

// logf adds a line to the console's own log (when it has one).
func (m *Model) logf(s string) {
	if m.cfg.Log != nil {
		m.cfg.Log(s)
	}
}

// tideStart swaps a waiting new maren in, off the loop, but only at a quiet
// moment (see tideWhy). The box is saved first, so unsent text is back after
// the swap. Why a tide waits is logged each time the reason changes.
func (m *Model) tideStart() { m.tideStartFor(m.cfg.TideReady, m.cfg.Busy) }

func (m *Model) tideStartFor(ready, busy func() string) {
	if why := m.tideWhyFor(ready, busy); why != "" {
		if why == "none" {
			why = ""
		}
		if why != "" && why != m.tideWaits {
			m.logf("tide waits: " + why)
		}
		m.tideWaits = why
		return
	}
	m.tideWaits = ""
	m.tideBusy = true
	m.saveStore() // what is in the box is on disk before the swap
	apply := m.cfg.ApplyTide
	go func() { m.tideCh <- apply() }()
}

func (m *Model) onTide(err error) {
	m.tideBusy = false
	if err != nil {
		m.tideAt = m.now()
		m.logf("tide failed (pid " + strconv.Itoa(os.Getpid()) + "): " + err.Error())
		m.say(spSea, part{Text: "the tide did not come in: " + err.Error(), Style: term.Red})
		return
	}
	m.restart, m.done = true, true
}

// Restart reports that a new maren came in and the deck ended to start again as it.
func (m *Model) Restart() bool { return m.restart }

// Quit reports whether the user chose to leave.
func (m *Model) Quit() bool { return m.quitting }

// Flush writes what is in the box now (the console ends, a tide swaps).
func (m *Model) Flush() { m.saveStore() }
