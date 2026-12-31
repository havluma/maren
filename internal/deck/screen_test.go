package deck

import (
	"strings"

	"github.com/havluma/carrier/width"
)

// onScreen plays what was written on a canvas without a bottom (carriage
// return, line feed, cursor up/down/column, erase) and gives the rows as they
// look at the end: the carrier writes only the cells that changed, so the
// text of a row is not in the byte stream in one piece.
func onScreen(s string) string {
	var rows [][]rune
	x, y := 0, 0
	set := func(r rune) {
		for len(rows) <= y {
			rows = append(rows, nil)
		}
		for len(rows[y]) <= x {
			rows[y] = append(rows[y], ' ')
		}
		rows[y][x] = r
	}
	put := func(r rune) {
		set(r)
		if width.Rune(r) > 1 { // a wide cell takes its neighbour too
			x++
			set(0)
		}
		x++
	}
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		switch c := rs[i]; {
		case c == '\r':
			x = 0
		case c == '\n':
			y++
		case c == 0x1b && i+1 < len(rs) && rs[i+1] == '[':
			j := i + 2
			for j < len(rs) && (rs[j] < 0x40 || rs[j] > 0x7e) {
				j++
			}
			if j >= len(rs) {
				i = j
				break
			}
			p := string(rs[i+2 : j])
			n := 0
			for _, d := range p {
				if d >= '0' && d <= '9' {
					n = n*10 + int(d-'0')
				}
			}
			if n == 0 {
				n = 1
			}
			switch rs[j] {
			case 'A':
				y = max(0, y-n)
			case 'B':
				y += n
			case 'G':
				x = n - 1
			case 'K':
				if y < len(rows) && x < len(rows[y]) {
					rows[y] = rows[y][:x]
				}
			case 'J':
				if y < len(rows) {
					if x < len(rows[y]) {
						rows[y] = rows[y][:x]
					}
					rows = rows[:y+1]
				}
			}
			i = j
		default:
			put(c)
		}
	}
	var b strings.Builder
	for _, r := range rows {
		b.WriteString(strings.TrimRight(strings.ReplaceAll(string(r), string(rune(0)), ""), " ") + "\n")
	}
	return b.String()
}
