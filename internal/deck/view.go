package deck

import (
	"fmt"
	"os"
	"strings"

	"github.com/havluma/carrier/msg"
	"github.com/havluma/carrier/term"
	"github.com/havluma/carrier/width"
	"github.com/havluma/maren/internal/caller"
)

// The view (F2, look-16): what the column shows of the lines it holds. Every line is
// kept with its kind, and a view only chooses what to show: nothing is dropped or rewritten,
// and the logs are not touched. A switch draws the column again once from the lines held.

// kind is what a line of the stream is; a view shows the kinds up to its most.
type kind int

const (
	kPerson kind = iota // the captain's words and the harbor's answers to him (and the console's own notes)
	kVessel             // the harbor and its vessels and deckhands: tells, asks, done, made, report
	kInner              // between the harbor's homes (harbor·laptop ↔ harbor·vant)
	kDraft              // a vessel's words while it thinks (~ draft)
)

// kept is a chunk held with its kind.
type kept struct {
	c chunk
	k kind
}

// views are what F2 goes round, in this order.
var views = []struct {
	name string
	most kind
}{{"all", kDraft}, {"no drafts", kInner}, {"chat + vessels", kVessel}, {"only chat", kPerson}}

// voiceKind classifies a line of a voice from its kind, from and to.
func voiceKind(x Voice) kind {
	v, at := x.Line, x.shown()
	switch {
	case v.Kind == msg.Words:
		return kDraft
	case caller.IsPerson(v.From) || caller.IsPerson(v.To):
		return kPerson
	case v.To != "" && isHarbor(collective(firstNonEmpty(v.From, at), at)) && isHarbor(collective(v.To, at)):
		return kInner
	}
	return kVessel
}

// shows says whether the view now shows lines of kind k.
func (m *Model) shows(k kind) bool { return k <= views[m.view].most }

// nextView goes on to the next view, keeps it in ViewFile, and draws the column again.
func (m *Model) nextView() {
	m.view = (m.view + 1) % len(views)
	m.viewHint()
	m.redrawView()
}

// toggleWidth (F3) switches the column between the middle column and the whole terminal width.
func (m *Model) toggleWidth() {
	m.full = !m.full
	m.redrawView()
}

// redrawView keeps the view and the width in ViewFile (the name, then "full" when full) and draws the column again.
func (m *Model) redrawView() {
	m.aboveRows = nil // the live rows follow the view: made again
	if m.cfg.ViewFile != "" {
		keep := views[m.view].name + "\n" + map[bool]string{true: "full\n"}[m.full]
		_ = os.WriteFile(m.cfg.ViewFile, []byte(keep), 0o644)
	}
	if m.region != nil {
		m.draw()         // the footer of this view first: Reset draws the footer the region has last been given
		m.redraw("view") // the one full redraw (look-9: new lines are appended)
	}
}

// mark makes a head row a head of a block of type t ("ask": the accent band): rows turns the mark into the band.
func mark(t, row string) string { return "\x00" + t + "\x00" + row }

// tint marks the head row (the second) of a block's rows as a head of type t.
func tint(rows []string, t string) []string {
	if len(rows) > 1 {
		rows[1] = mark(t, rows[1])
	}
	return rows
}

// headBg gives a marked head row the accent band (see band).
func (m *Model) headBg(row, t string, w int) string { return band(m.r.Light)(row, t, w) }

// band gives a head row of type "ask" the accent background, w wide from its left edge (the resets
// inside the row bring it back; faint is lost on it, so a light grey there); any other row stays.
func band(light bool) func(row, t string, w int) string {
	li := map[bool]int{false: 0, true: 1}[light]
	return func(row, t string, w int) string {
		if t != "ask" {
			return row
		}
		bg := fmt.Sprintf("\x1b[48;5;%dm", accentBg[li])
		row = strings.ReplaceAll(row, "\x1b["+term.Dim+"m", fmt.Sprintf("\x1b[38;5;%dm", [2]int{252, 238}[li]))
		return bg + strings.ReplaceAll(row, "\x1b[0m", "\x1b[0m"+bg) + strings.Repeat(" ", max(w-width.String(row), 0)) + "\x1b[0m"
	}
}

// loadView brings back the view of the last console (a tide or a restart does not reset it).
func (m *Model) loadView() {
	if b, err := os.ReadFile(m.cfg.ViewFile); err == nil && m.cfg.ViewFile != "" {
		name, rest, _ := strings.Cut(strings.TrimSpace(string(b)), "\n")
		name, m.full = strings.TrimSpace(name), strings.TrimSpace(rest) == "full"
		switch name { // the names before the views stopped naming a person (legacy view files)
		case "Erik + vessels":
			name = "chat + vessels"
		case "only Erik":
			name = "only chat"
		}
		for i, v := range views {
			if v.name == name {
				m.view = i
			}
		}
	}
	m.viewHint()
}

// viewHint is the box's keys row, with the view now.
func (m *Model) viewHint() {
	m.box.KeysHint = "Enter speaks · Alt+Enter new line · Tab names · Ctrl+S keep · Ctrl+D saved · F2 view: " + views[m.view].name + " · F3 width · PgUp scroll"
}
