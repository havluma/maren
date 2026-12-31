package deck

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/havluma/carrier/msg"
	"github.com/havluma/carrier/term"
)

// screenH plays what was written on a terminal h rows high (it scrolls at the bottom) and
// gives its rows as they look at the end.
func screenH(s string, w, h int) []string {
	blank := func() []rune { return []rune(strings.Repeat(" ", w)) }
	rows := make([][]rune, h)
	for i := range rows {
		rows[i] = blank()
	}
	x, y := 0, 0
	sx, sy := 0, 0 // ESC 7 saves the cursor, ESC 8 puts it back
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		c := rs[i]
		switch {
		case c == 0x1b && i+1 < len(rs) && (rs[i+1] == '7' || rs[i+1] == '8'):
			if rs[i+1] == '7' {
				sx, sy = x, y
			} else {
				x, y = sx, sy
			}
			i++
		case c == '\r':
			x = 0
		case c == '\n':
			if y == h-1 {
				rows = append(rows[1:], blank())
			} else {
				y++
			}
		case c == 0x1b && i+1 < len(rs) && rs[i+1] == '[':
			j := i + 2
			for j < len(rs) && (rs[j] < 0x40 || rs[j] > 0x7e) {
				j++
			}
			if j >= len(rs) {
				return nil
			}
			p := strings.TrimLeft(string(rs[i+2:j]), "?")
			n, _ := strconv.Atoi(p)
			n = max(n, 1)
			switch rs[j] {
			case 'A':
				y = max(0, y-n)
			case 'B':
				y = min(h-1, y+n)
			case 'G':
				x = n - 1
			case 'K':
				for k := x; k < w; k++ {
					rows[y][k] = ' '
				}
			case 'H':
				x, y = 0, 0
			case 'L': // insert n blank rows at the cursor's row: the rows under it move down
				n = min(n, h-y)
				ins := make([][]rune, n)
				for k := range ins {
					ins[k] = blank()
				}
				rows = append(append(append([][]rune{}, rows[:y]...), ins...), rows[y:h-n]...)
			case 'J':
				if p == "2" || p == "3" {
					for r := range rows {
						rows[r] = blank()
					}
					break
				}
				for k := x; k < w; k++ {
					rows[y][k] = ' '
				}
				for r := y + 1; r < h; r++ {
					rows[r] = blank()
				}
			}
			i = j
		case c >= ' ':
			if x < w {
				rows[y][x] = c
			}
			x++
		}
	}
	var out []string
	for _, r := range rows {
		out = append(out, strings.TrimRight(string(r), " "))
	}
	return out
}

// In every view the newest block's last row sits just above the footer (the live rows, the
// horizon line, the box and its hint): nothing of it is under them.
func TestViewKeepsTheLastRowAboveTheFooter(t *testing.T) {
	const w, h = 100, 24
	for vi, v := range views {
		t.Run(v.name, func(t *testing.T) {
			var buf bytes.Buffer
			m := New(Config{})
			m.attach(&buf, w)
			m.h = h
			m.start()
			m.viewHint()
			m.nextTide = "Mon 21:37"
			m.live = []LiveItem{{Deckhand: true, Name: "stream-look", What: "the look of the stream", Step: "writing the tests", Since: m.now()}}
			for i := 0; i < 8; i++ {
				m.onNews([]News{{Voice: &Voice{Vessel: "island", Line: msg.Voice{Time: m.started.Add(time.Second), Message: msg.Message{Kind: msg.Tell, From: "island", To: "captain", Text: fmt.Sprintf("ANSWER-%d %s\n\n- first point\n- LASTROW-%d", i, strings.Repeat("word ", 60), i)}}}}})
			}
			m.horizon = m.makeHorizon()
			m.draw()
			for i := 0; i < vi; i++ { // F2 from "all" to the view, as the captain does
				m.onEvent(term.F(2, 0))
				m.draw()
			}
			scr := screenH(buf.String(), w, h)
			foot := m.region.Rows()
			last := -1
			for i, r := range scr {
				if strings.Contains(r, "LASTROW-7") {
					last = i
				}
			}
			if last < 0 {
				t.Fatalf("the last row is not on the screen:\n%s", strings.Join(scr, "\n"))
			}
			if want := h - foot - 1; last != want {
				t.Errorf("last row at screen row %d, want %d just above the %d footer rows:\n%s", last, want, foot, strings.Join(scr, "\n"))
			}
		})
	}
}
