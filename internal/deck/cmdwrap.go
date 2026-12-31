package deck

import (
	"strings"

	"github.com/havluma/carrier/stream"
	"github.com/havluma/carrier/width"
)

// wrapCmd is a command word for word in rows of at most w columns (a "⟲ cmd" row, probe.go):
// its own line breaks kept, broken at spaces, a word longer than a row broken in the
// middle. Nothing is cut or left out (the captain's rule: nothing folds, hides or is cut with "…").
func wrapCmd(cmd string, w int) []string {
	w = max(w, 4)
	var rows []string
	for _, line := range strings.Split(stream.Plain(cmd), "\n") {
		line = strings.TrimRight(line, " ")
		var cur []rune
		curW := 0
		next := func() { rows, cur, curW = append(rows, strings.TrimRight(string(cur), " ")), nil, 0 }
		for _, word := range strings.SplitAfter(line, " ") { // each word with the space after it
			if ww := width.String(strings.TrimRight(word, " ")); curW > 0 && curW+ww > w {
				next()
			}
			for _, c := range word {
				cw := width.Rune(c)
				if c == ' ' && curW+cw > w {
					continue // a space at the end of a row
				}
				if curW+cw > w {
					next()
				}
				cur, curW = append(cur, c), curW+cw
			}
		}
		next()
	}
	return rows
}
