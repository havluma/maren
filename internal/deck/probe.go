package deck

import (
	"slices"
	"strings"
	"time"

	"github.com/havluma/carrier/msg"
	"github.com/havluma/carrier/stream"
	"github.com/havluma/carrier/term"
	"github.com/havluma/maren/internal/caller"
)

// What the console shows comes to it pushed (Config.Follow): each line of the
// harbor's voice, of a vessel's voice and of the sea's journal as it is written, and the
// state (what runs, what waits) each time it changes. The loop only applies a
// push (onNews): it prints, sets the live blocks and the horizon, and reads no
// file. What comes while the harbor streams its own answer waits for its end.

// News is one push: one of its fields is set.
type News struct {
	Voice *Voice    // a line a vessel said
	Event *SeaEvent // a line of the sea's journal
	State *Sea      // the state now (its Events are not used)
	Note  string    // one dim line ("harbor·vant: not reachable")
	Doing string    // a command the harbor runs: one dim line "  ⟲ cmd"
}

// Voice is a line a vessel said.
type Voice struct {
	Vessel string
	Name   string // the sender's collective name its header shows ("harbor·laptop"; "": Vessel)
	ID     string // the harbor's: where the line starts in its voice (vessel follow)
	Line   msg.Voice
}

// shown is the name of the voice's source in a header.
func (x Voice) shown() string { return firstNonEmpty(x.Name, x.Vessel) }

// onNews applies the pushes that came together: the voices and the
// news each in one print, however many.
func (m *Model) onNews(ns []News) {
	var vs []Voice
	var evs []SeaEvent
	drain := func() { // what came before is shown before what comes now: one stream in arrival order
		if m.busy() {
			m.lateVoices = append(m.lateVoices, vs...)
		} else {
			m.printVoices(vs)
		}
		vs = nil
	}
	y, mo, d := m.started.Date()
	today := time.Date(y, mo, d, 0, 0, 0, 0, m.started.Location())
	for _, n := range ns {
		harbor := n.Voice != nil && isHarbor(n.Voice.Vessel)
		if harbor && n.Voice.ID != "" {
			if m.lastID == nil {
				m.lastID = map[string]string{}
			}
			m.lastID[n.Voice.Vessel] = n.Voice.ID
		}
		if n.Note != "" {
			m.say(spSea, part{Text: n.Note, Style: term.Dim})
		}
		if n.Doing != "" { // one grey line, in arrival order with the blocks before it
			drain()
			m.printKind(func(r renderer) []string {
				c := stream.Palette[spDeckhand].Dark // amber ⟲: a command runs (the captain, 16:01)
				if r.Light {
					c = stream.Palette[spDeckhand].Light
				}
				var rows []string // the whole command, wrapped under its first char (nothing cut: the captain's rule)
				for i, l := range wrapCmd(n.Doing, r.Width()-5) {
					lead := "    "
					if i == 0 {
						lead = "  " + term.Paint("⟲", sgr("38", c)) + " "
					}
					rows = append(rows, lead+term.Paint(l, term.Dim))
				}
				return rows
			}, kDraft)
			continue
		}
		if n.Voice != nil && caller.IsPerson(n.Voice.Line.From) {
			if m.personID == nil {
				m.personID = map[string]string{}
			}
			if strings.Contains(n.Voice.Line.Text, "ping: answer one word") {
				m.personID[n.Voice.ID] = "a ping"
			}
		}
		if n.Voice != nil && fromSibling(*n.Voice) {
			continue // drawn from its own home's voice
		}
		if n.Voice != nil && !m.started.IsZero() && n.Voice.Line.Time.Before(today) {
			continue // an earlier day is not replayed at a start (voice.log keeps it)
		}
		if n.Voice != nil && (n.Voice.Line.Kind == msg.Words || caller.IsPerson(n.Voice.Line.To)) {
			drain()
		}
		if n.Voice != nil && m.before(*n.Voice) { // the console before drew it: kept for a resize, not drawn
			if n.Voice.Line.Kind != msg.Words {
				m.oldVs = append(m.oldVs, *n.Voice)
				slices.SortStableFunc(m.oldVs, func(a, b Voice) int { return a.Line.Time.Compare(b.Line.Time) })
				m.oldVs = m.oldVs[max(len(m.oldVs)-maxChunks, 0):] // held like the chunks: a view or resize shows them all
			}
			continue
		}
		switch {
		case n.Voice != nil && n.Voice.Line.Kind == msg.Words: // streams as it comes, even while the harbor answers
			if harbor && !m.resumed && n.Voice.Line.Time.Before(m.started.Add(-5*time.Second)) {
				continue // the harbor's past: its lines to the captain say what it said
			}
			m.printWords(*n.Voice)
		case harbor && m.harborLine(*n.Voice): // shown already
		case harbor && caller.IsPerson(n.Voice.Line.From): // said before, or at another console
			m.remember(n.Voice.Line.Text)
			if m.busy() && strings.HasPrefix(n.Voice.Line.About, "via ") { // by a channel (vessel append --via): no echo of words typed here, so never held: its answer comes below it
				m.printVoices([]Voice{*n.Voice})
				continue
			}
			vs = append(vs, *n.Voice)
		case n.Voice != nil:
			vs = append(vs, *n.Voice)
		case n.Event != nil:
			evs = append(evs, *n.Event)
		case n.State != nil:
			m.takeLive(*n.State)
			m.tideNewsFor(n.State.Ready)
			if n.State.Ready != "" {
				m.tideLook()
			}
		}
	}
	drain()
	m.takeEvents(evs)
	m.horizon = m.makeHorizon()
	m.flush()
}

// printVoices shows what the vessels said (all of it, whole: nothing is
// summarised), each line appended at the bottom in one print (a start's replay by time).
func (m *Model) printVoices(vs []Voice) {
	now, rows, n0 := m.now(), []string(nil), m.printed
	for _, x := range m.lastOld(vs) {
		n, c := m.printed, m.voiceChunk(x, now)
		if m.sameAsDraft(x) {
			v := x.Line
			c = func(r renderer) []string {
				return liveSame(r, collective(firstNonEmpty(v.From, x.shown()), x.shown()), v.Time, now)
			}
		}
		rows = append(rows, m.keep(c, voiceKind(x))...)
		if m.printed > n {
			m.lastText, m.lastN = x.Line.Text, m.printed
		}
	}
	if len(rows) > 0 {
		m.pend = append(m.pend, rows...)
	}
	if m.printed > n0 { // held, even when the view hides it: no draft goes on across it
		m.open = 0
	}
}

// voiceChunk is x as a block of the stream.
func (m *Model) voiceChunk(x Voice, now time.Time) chunk {
	v, who := x.Line, m.label(x.Line.About)
	if v.From == "" { // a line of the first format has no name
		v.From = x.shown()
	}
	return func(r renderer) []string {
		row := voiceBlock(r, m.person(), v, x.shown(), now, who)
		if isHarbor(x.Vessel) && caller.IsPerson(v.To) {
			row = headed(row, who)
		}
		return row
	}
}

// before says whether a resumed deck's line was drawn by the console before the tide: a
// harbor's up to the last id that console took (handed over: none lost in the swap, none
// twice), any other's (or a harbor's with no id handed over) older than the start.
func (m *Model) before(x Voice) bool {
	if !m.resumed || !x.Line.Time.Before(m.started) {
		return false
	}
	if id, ok := m.hand[x.Vessel]; ok && isHarbor(x.Vessel) {
		if id == x.ID {
			m.hand[x.Vessel] = "" // what follows is new
		}
		return id != ""
	}
	return x.Line.Time.Before(m.started.Truncate(time.Second))
}

// tideProbe is what a look at a waiting tide found (read off the loop: the
// tide's marker and whether the harbor works are files and processes).
type tideProbe struct {
	ver  string // the tide that waits ("" none)
	busy string // why now is not a quiet moment
}

// tideLook looks off the loop whether the waiting tide may come in now; while
// a tide waits it is looked at again (tideC), else no timer runs.
func (m *Model) tideLook() {
	if m.probing || m.cfg.TideReady == nil {
		return
	}
	m.probing = true
	ready, busy := m.cfg.TideReady, m.cfg.Busy
	go func() {
		p := &tideProbe{ver: ready()}
		if p.ver != "" && busy != nil {
			p.busy = busy()
		}
		m.probeCh <- p
	}()
}

func (m *Model) onTideProbe(p *tideProbe) {
	m.probing = false
	m.tideStartFor(func() string { return p.ver }, func() string { return p.busy })
	m.tideNewsFor(p.ver)
	m.horizon = m.makeHorizon()
}

// tideEvery is how often a waiting tide looks for its quiet moment.
var tideEvery = 5 * time.Second

// tideC fires while a tide waits (its quiet moment is looked for every tideEvery). Its timer
// lives across turns of the loop: one made anew each turn never fired while the spinner ran,
// so a tide that waited for a working harbor waited forever (25 Nov).
func (m *Model) tideC() <-chan time.Time {
	if m.tideVer == "" || m.probing || m.tideBusy {
		if m.tideT != nil {
			m.tideT.Stop()
			m.tideT = nil
		}
		return nil
	}
	if m.tideT == nil {
		m.tideT = time.NewTimer(tideEvery)
	}
	return m.tideT.C
}

// clockC fires while live blocks show: their "running 3m" is drawn again.
func (m *Model) clockC() <-chan time.Time {
	if len(m.live) == 0 {
		return nil
	}
	return time.After(30 * time.Second)
}
