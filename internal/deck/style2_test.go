package deck

import (
	"io"
	"regexp"
	"strings"
	"testing"
	"time"
)

var sgrRe = regexp.MustCompile("\x1b\\[([0-9;]*)m")

// sgrHas: the SGR parameters of row hold p as an attribute (colour numbers after 38;5 / 48;5 skipped).
func sgrHas(row, p string) bool {
	for _, mm := range sgrRe.FindAllStringSubmatch(row, -1) {
		ps := strings.Split(mm[1], ";")
		for i := 0; i < len(ps); i++ {
			if (ps[i] == "38" || ps[i] == "48") && i+1 < len(ps) && ps[i+1] == "5" {
				i += 2
				continue
			}
			if ps[i] == p {
				return true
			}
		}
	}
	return false
}

// Style slice 2: a draft is dim grey, never italic, its text whole (dark and light terminals).
func TestStyle2DraftDimNoItalic(t *testing.T) {
	for _, light := range []bool{false, true} {
		m := New(Config{Light: light})
		m.attach(io.Discard, 100)
		at := time.Now()
		body := "DRAFTSTART the stream places a turn's words in full DRAFTEND"
		for _, more := range []bool{false, true} {
			rows := liveDraft(m.r, "draftname", "turn", at, at, body, more)
			text := ""
			for _, row := range rows {
				if sgrHas(row, "3") {
					t.Errorf("light=%v more=%v: italic in a draft row: %q", light, more, row)
				}
				if strings.Contains(row, "DRAFTSTART") {
					text = row
				}
			}
			if !strings.Contains(strip(strings.Join(rows, "\n")), "DRAFTEND") {
				t.Errorf("light=%v: draft text not whole: %q", light, rows)
			}
			if text == "" {
				t.Fatalf("light=%v: no text row: %q", light, rows)
			}
			grey := sgr("38", map[bool]int{false: 245, true: 243}[light])
			if !strings.Contains(text, grey+"m") {
				t.Errorf("light=%v: draft text not grey: %q", light, text)
			}
			if !light && !sgrHas(text, "2") {
				t.Errorf("draft text not dim on a dark terminal: %q", text)
			}
		}
	}
}
