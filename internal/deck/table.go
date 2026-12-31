package deck

import (
	"strings"

	"github.com/havluma/carrier/stream"
	"github.com/havluma/carrier/term"
	"github.com/havluma/carrier/width"
)

func isBar(l string) bool { return strings.HasPrefix(strings.TrimSpace(l), "|") }

// bodyRows is a part behind the speaker's bar: markdown tables as bordered tables, the rest as it was.
func bodyRows(r renderer, sp stream.Speaker, p part) []string {
	lines, plain, out := strings.Split(p.Text, "\n"), "", []string(nil)
	flush := func() {
		out, plain = append(out, r.More(sp, part{Text: plain, Style: p.Style})...), ""
	}
	for i := 0; i < len(lines); i++ {
		if sep := i+1 < len(lines) && strings.Trim(lines[i+1], "|-: \t") == "" && strings.Contains(lines[i+1], "-"); !isBar(lines[i]) || !sep {
			plain += lines[i] + "\n"
			continue
		}
		j := i + 2
		for j < len(lines) && isBar(lines[j]) {
			j++
		}
		flush()
		out = append(out, tableRows(r, sp, append([]string{lines[i]}, lines[i+2:j]...))...)
		i = j - 1
	}
	flush()
	return out
}

// tableRows draws table lines (header first) with borders, wrapping cells inside the columns to fit the row.
func tableRows(r renderer, sp stream.Speaker, lines []string) (out []string) {
	bar, cells := term.Paint(stream.Bar, sp.Colour(r.Light))+" ", [][]string{}
	for _, l := range lines {
		cells = append(cells, strings.Split(strings.Trim(strings.TrimSpace(stream.Plain(l)), "|"), "|"))
	}
	w, total := make([]int, len(cells[0])), 1
	for i := range w {
		for _, row := range cells {
			w[i] = max(w[i], width.String(strings.TrimSpace(row[min(i, len(row)-1)])))
		}
		total += w[i] + 3
	}
	for k := 0; total > r.Width()-2; total-- { // too wide: the widest column gets narrower
		for i := range w {
			if w[i] > w[k] {
				k = i
			}
		}
		if w[k] <= 4 {
			break
		}
		w[k]--
	}
	edge := func(l, m, e string) string {
		var s []string
		for _, x := range w {
			s = append(s, strings.Repeat("─", x+2))
		}
		return bar + l + strings.Join(s, m) + e
	}
	out = append(out, edge("┌", "┬", "┐"))
	for ri, row := range cells {
		cols, height := [][]string{}, 1
		for i, x := range w {
			c := ""
			if i < len(row) {
				c = strings.ReplaceAll(strings.TrimSpace(row[i]), "**", "")
			}
			cols = append(cols, stream.Wrap(c, x, x))
			height = max(height, len(cols[i]))
		}
		for h := 0; h < height; h++ {
			s := "│"
			for i, x := range w {
				t := ""
				if h < len(cols[i]) {
					t = cols[i][h]
				}
				pad := strings.Repeat(" ", max(x-width.String(t), 0))
				if ri == 0 {
					t = term.Paint(t, term.Bold)
				}
				s += " " + t + pad + " │"
			}
			out = append(out, bar+s)
		}
		if ri == 0 {
			out = append(out, edge("├", "┼", "┤"))
		}
	}
	return append(out, edge("└", "┴", "┘"))
}
