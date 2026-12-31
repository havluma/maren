package deck

import (
	"io"
	"strings"
	"testing"
	"time"

	"github.com/havluma/carrier/width"
)

// plain: rows as a column with no margin draws them (each head a row of its own), unbanded.
func plain(rows []string) []string {
	return gutter(rows, 100, "", func(row, _ string, _ int) string { return row })
}

// On a terminal wider than the column a block's head sits in the left margin, on the row of its
// first text; the harbor's answer to the captain is shaped as his words: a bar "▌", no box.
func TestGutterHeadAndFullBox(t *testing.T) {
	m := New(Config{})
	m.attach(io.Discard, 270)
	at := time.Now()
	talk := m.rows(func(r renderer) []string {
		return liveTalk(r, "harbor·vant", "harbor·vant", "gutterlabel", at, at, "TALKBODY")
	})
	found := false
	for _, row := range talk {
		s := strip(row)
		if i := strings.Index(s, "gutterlabel"); i >= 0 && strings.Contains(s, "TALKBODY") {
			found = true
			if c := width.String(s[:i]); c >= 80 {
				t.Errorf("head at column %d, want it left of the column (80): %q", c, s)
			}
		}
	}
	if !found {
		t.Errorf("no row holds both the head and the first text: %q", talk)
	}
	box := m.rows(func(r renderer) []string { return liveReply(r, "Ada", "harbor", at, at, "ANSWERBODY") })
	if s := strip(strings.Join(box, "\n")); !strings.Contains(s, "▌ ANSWERBODY") || strings.ContainsAny(s, "│╭╰") {
		t.Errorf("the answer is not barred as the captain's words, or has a box: %q", box)
	}
}

// A labelled news event (its head marked by tint, then headed): at w=270 (column 111, margin
// 80) the head with its label sits in the gutter, on the row of the event's text.
func TestGutterLabelledEvent(t *testing.T) {
	m := New(Config{})
	m.attach(io.Discard, 270)
	at := time.Now()
	rows := m.rows(func(r renderer) []string {
		return headed(liveEvent(r, "Ada", SeaEvent{At: at, Who: "newsisland", What: "EVENTBODY"}, at), "a ping")
	})
	found := false
	for _, row := range rows {
		s := strip(row)
		if strings.Contains(s, "\x00") || strings.Contains(s, "\x01") {
			t.Errorf("a mark or a gutter code left in a row: %q", s)
		}
		if strings.Contains(s, "a ping") && !strings.Contains(s, "EVENTBODY") {
			t.Errorf("the label on a row of its own, not in the gutter: %q", s)
		}
		i, j := strings.Index(s, "a ping"), strings.Index(s, "EVENTBODY")
		if i < 0 || j < 0 {
			continue
		}
		found = true
		if c := width.String(s[:j]); c != 80 { // the text at the column's left edge
			t.Errorf("text at column %d, want 80: %q", c, s)
		}
		if c := width.String(s[:i]) + width.String("a ping"); c > 78 {
			t.Errorf("label ends at column %d, want ≤ 78 (the gutter): %q", c, s)
		}
	}
	if !found {
		t.Errorf("no row holds the labelled head and the event's text: %q", rows)
	}
}

// At w=270 (column 111 from column 80) every kind of block has its head in the gutter, on the
// row of its first text, and its body over the whole column; a draft's more has no head.
func TestGutterBlockKinds(t *testing.T) {
	m := New(Config{})
	m.attach(io.Discard, 270)
	at := time.Now()
	body := "BODYSTART" + strings.Repeat(" lorem ipsum", 40)
	for _, c := range []struct {
		name, head string // head: a piece of the head ("": none)
		block      chunk
	}{
		{"loud", "HEADLOUD", func(r renderer) []string { return loud(styles(r.Width()+1, r.Light), "HEADLOUD", body) }},
		{"loud talk", "vantloud", func(r renderer) []string {
			return liveTalk(r, "harbor·vant", "vantloud", "tell", at, at, body+" ⌛ captain")
		}},
		{"question", "askname", func(r renderer) []string { return liveQuestion(r, "askname", "ask", at, at, body) }},
		{"event", "eventisland", func(r renderer) []string {
			return liveEvent(r, "Ada", SeaEvent{At: at, Who: "eventisland", What: body}, at)
		}},
		{"loud event", "loudisland", func(r renderer) []string {
			return liveEvent(r, "Ada", SeaEvent{At: at, Who: "loudisland", What: body + " ⌛ captain"}, at)
		}},
		{"draft", "draftname", func(r renderer) []string { return liveDraft(r, "draftname", "turn", at, at, body, false) }},
		{"draft more", "", func(r renderer) []string { return liveDraft(r, "draftname", "turn", at, at, body, true) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			rows := m.rows(c.block)
			first, widest := -1, 0
			for i, row := range rows {
				s := strip(row)
				widest = max(widest, width.String(strings.TrimRight(s, " ")))
				j := strings.Index(s, "BODYSTART")
				if j >= 0 {
					first = i
					if c := width.String(s[:j]); c < 80 || c > 82 {
						t.Errorf("first text at column %d, want 80..82 (the column, behind its bar): %q", c, s)
					}
				}
				h := strings.Index(s, c.head)
				switch {
				case c.head == "" && strings.Contains(s, "draftname"):
					t.Errorf("a draft's more with a head: %q", s)
				case c.head == "" || h < 0:
				case j < 0:
					t.Errorf("head on a row of its own, not in the gutter: %q", s)
				case width.String(strings.TrimRight(s[:j], " ▌")) > 78:
					t.Errorf("head ends at column %d, want ≤ 78 (the gutter): %q", width.String(strings.TrimRight(s[:j], " ▌")), s)
				}
			}
			if first < 0 {
				t.Fatalf("no first text: %q", rows)
			}
			if c.head != "" && !strings.Contains(strip(rows[first]), c.head) {
				t.Errorf("the head %q not beside the first text: %q", c.head, rows)
			}
			if widest < 80+111-12 || widest > 80+111 {
				t.Errorf("body %d columns to its right edge, want the column's (%d..%d): %q", widest, 80+111-12, 80+111, rows)
			}
		})
	}
}
