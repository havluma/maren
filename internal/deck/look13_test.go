package deck

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

// look-13: at 200 columns the running jobs' rows and the "now the harbor answers" line start at
// the messages' column's left margin (45), no row wider than the column; at 100 columns, at col 0.
func TestLook13JobsAndAnswersInTheColumn(t *testing.T) {
	for _, w := range []int{200, 100} {
		var buf bytes.Buffer
		m := New(Config{})
		m.attach(&buf, w)
		m.live = []LiveItem{{Key: "k", Deckhand: true, Name: "JOBNAME", What: "a chore", Since: time.Now()}}
		m.turns = []*turn{{at: time.Now()}}
		m.horizon = m.makeHorizon()
		want := map[int]int{200: 45, 100: 0}[w]
		var job, answers bool
		live, below := m.above()
		for _, l := range append(live, below...) {
			l = strip(l)
			if strings.TrimSpace(l) == "" {
				continue
			}
			if lead := len(l) - len(strings.TrimLeft(l, " ")); lead < want || w > colW && len([]rune(l)) > want+colW {
				t.Errorf("%d cols: a row above the box is not in the column (margin %d): %q", w, want, l)
			}
			if strings.Contains(l, "JOBNAME") && !strings.Contains(l, "deckhand") && !job {
				job = strings.HasPrefix(l, strings.Repeat(" ", want)) && l[want] != ' '
			}
			if strings.Contains(l, "now the harbor answers") {
				answers = strings.HasPrefix(l, strings.Repeat(" ", want)) && l[want] != ' '
			}
		}
		if !job || !answers {
			t.Errorf("%d cols: the jobs row at the margin %v, the answers line %v", w, job, answers)
		}
	}
}
