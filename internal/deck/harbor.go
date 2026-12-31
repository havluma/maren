package deck

import (
	"strings"
	"time"

	"github.com/havluma/carrier/msg"
	"github.com/havluma/carrier/spinner"
	"github.com/havluma/carrier/term"
	"github.com/havluma/maren/internal/caller"
)

// The harbor is a vessel the console speaks to through two commands only (vessel append,
// vessel follow; ssh may stand in front of them): what the captain sends is appended to its inbox
// (Config.Append, which gives the id of his words), and its answer comes in its voice
// (Config.Follow pushes its lines): the line to the captain that says re: <id>. A turn is the wait for
// that line; a failed turn of the harbor (need · turn) ends every wait.
//
// The captain is never held back by a turn that runs: what he sends while the harbor answers reaches
// its running turn between its steps.

// appended is an append that came back: the id of the captain's words, or what failed.
type appended struct {
	t   *turn
	id  string
	err error
}

// turn is one message of the captain's the harbor answers.
type turn struct {
	id string    // "" until the append came back
	at time.Time // when the captain sent it
}

// busy reports whether the harbor answers the captain now.
func (m *Model) busy() bool { return len(m.turns) > 0 }

// ask gives text to the harbor; its answer comes in its voice.
func (m *Model) ask(text string) {
	if m.cfg.Append == nil {
		m.say(spSea, part{Text: "✗ no harbor here", Style: term.Red})
		return
	}
	t := &turn{at: m.now()}
	if len(m.turns) == 0 {
		frames := spinner.Sea
		if m.cfg.OnOar != nil && m.cfg.OnOar() {
			frames = spinner.Swell
		}
		m.spin = spinner.New(frames)
		m.spin.Start()
	}
	m.turns = append(m.turns, t)
	m.box.Busy, m.box.Spin = true, m.spin.Frame()
	m.horizon = m.makeHorizon()
	ch, add := m.tch, m.cfg.Append
	go func() {
		id, err := add(text)
		ch <- appended{t, id, err}
	}()
}

// onAppended: the captain's words are in the harbor's inbox (their answer is waited for), or not.
func (m *Model) onAppended(d appended) {
	if d.err != nil {
		m.endTurn(d.t, "✗ the harbor did not get it: "+d.err.Error())
		return
	}
	d.t.id = d.id
	m.sent[d.id] = true
	if m.answered[d.id] { // its answer came before the append said its id
		m.endTurn(d.t, "")
	}
}

// harborLine: a line of the harbor's voice; an answer ends the waits it answers (true: it
// is shown already).
func (m *Model) harborLine(v Voice) (shown bool) {
	l := v.Line
	switch {
	case caller.IsPerson(l.From):
		return m.sent[v.ID] || v.Vessel != "harbor" // shown when he typed it (the harbor's echo: harbors_also's never)
	case v.Vessel == "harbor" && l.Kind == msg.Need && l.About == "turn":
		for len(m.turns) > 0 {
			m.endTurn(m.turns[0], "")
		}
	case caller.IsPerson(l.To) && strings.HasPrefix(l.About, "re: "):
		for _, id := range strings.Split(strings.TrimPrefix(l.About, "re: "), ",") {
			id = strings.TrimSpace(id)
			m.answered[id] = true
			for _, t := range m.turns {
				if t.id == id {
					m.endTurn(t, "")
					break
				}
			}
		}
	}
	if caller.IsPerson(l.To) { // its own block at once, below its words (they stay, a draft)
		m.printVoices([]Voice{v})
		return true
	}
	return false
}

// label is what the answer's re: id says started the harbor's turn: "a ping"; "" the captain or not known.
func (m *Model) label(about string) string {
	re := strings.TrimPrefix(reOf(about), "re: ")
	return m.personID[strings.TrimSpace(strings.Split(re, ",")[0])]
}

// headed adds the label to the head of a block: "harbor·laptop → you 16:25 · a ping".
func headed(rows []string, label string) []string {
	if label == "" || len(rows) < 2 {
		return rows
	}
	l := term.Paint(" · "+label, term.Dim)
	mk, row := "", rows[1] // a head tint marked ("\x00t\x00"): the mark stays in front
	if t, ok := strings.CutPrefix(row, "\x00"); ok {
		if t, rest, ok := strings.Cut(t, "\x00"); ok {
			mk, row = "\x00"+t+"\x00", rest
		}
	}
	if g, ok := strings.CutPrefix(row, "\x01"); ok { // a head for the gutter (gut): in the margin too
		p := strings.SplitN(g, "\x01", 3)
		rows[1] = mk + "\x01" + p[0] + l + "\x01" + p[1] + "\x01" + p[2] + l
		return rows
	}
	rows[1] += l
	return rows
}

// reOf is the "re: <ids>" of an About ("turn · re: 12", "re: 12"; "" none).
func reOf(about string) string {
	if i := strings.Index(about, "re: "); i >= 0 {
		re, _, _ := strings.Cut(about[i:], " · ") // "turn · re: 120 · by: …": the re: only
		return re
	}
	return ""
}

// byOf is a turn's cause in its About ("turn · by: wake 3"): "wake 3"; "": none said.
func byOf(about string) string {
	if _, by, ok := strings.Cut(about, "by: "); ok {
		by, _, _ = strings.Cut(by, " · ")
		return by
	}
	return ""
}

// endTurn ends the wait for t (failed: what failed); when the last ended, what waited is shown.
func (m *Model) endTurn(t *turn, failed string) {
	for i, o := range m.turns {
		if o == t {
			m.turns = append(m.turns[:i:i], m.turns[i+1:]...)
			break
		}
	}
	if len(m.turns) == 0 {
		m.spin.Stop()
		m.box.Busy, m.box.Spin = false, ""
		m.flushLate()
	}
	m.horizon = m.makeHorizon()
	if failed != "" {
		m.say(spSea, part{Text: failed, Style: term.Red})
	}
}

// doneEvery is how often a wait for the harbor's answer looks whether the harbor is done.
var doneEvery = 3 * time.Second

// doneC fires while the captain waits for an answer and HarborWaits can tell (its timer lives across
// turns of the loop, as the spinner turns it often).
func (m *Model) doneC() <-chan time.Time {
	if !m.busy() || m.cfg.HarborWaits == nil || m.doneLate {
		if m.doneT != nil {
			m.doneT.Stop()
			m.doneT = nil
		}
		return nil
	}
	if m.doneT == nil {
		m.doneT = time.NewTimer(doneEvery)
	}
	return m.doneT.C
}

// doneLook reads off the loop since when the harbor waits.
func (m *Model) doneLook() {
	m.doneLate = true
	f, ch := m.cfg.HarborWaits, m.doneCh
	go func() { ch <- f() }()
}

// onHarborWaits ends the waits for words sent before the harbor began to wait: it is done
// with them, whether or not their answer line came (25 Nov: a console waited 25 minutes).
func (m *Model) onHarborWaits(since time.Time) {
	m.doneLate = false
	if since.IsZero() {
		return
	}
	for _, t := range append([]*turn(nil), m.turns...) {
		if t.id != "" && t.at.Before(since) {
			m.endTurn(t, "")
		}
	}
}

// stopWaiting ends every wait (Ctrl+C): the harbor's turn goes on and its answer still comes.
func (m *Model) stopWaiting() {
	if len(m.turns) == 0 {
		return
	}
	for len(m.turns) > 0 {
		m.endTurn(m.turns[0], "")
	}
	m.say(spSea, part{Text: "(no longer waiting: its answer still comes in the stream)", Style: "2"})
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}
