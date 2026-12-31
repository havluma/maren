package deck

import (
	"io"
	"strings"
	"testing"
	"time"
)

// style1: the harbor's answer to the captain has the shape of the captain's own words: the head "harbor  HH:MM"
// beside a bar "▌" at the left of its text, no rounded box.
func TestStyle1AnswerShapedAsPersonWords(t *testing.T) {
	m := New(Config{})
	m.attach(io.Discard, 200)
	at := time.Now()
	rows := m.rows(func(r renderer) []string { return liveReply(r, "Ada", "harbor", at, at, "The lanes proposal") })
	if len(rows) < 2 {
		t.Fatalf("too few rows: %q", rows)
	}
	if r1 := strip(rows[1]); !strings.Contains(r1, "harbor  ") || !strings.Contains(r1, "▌ The lanes proposal") || strings.Contains(strings.Join(rows, "\n"), "╭") {
		t.Errorf("row 1 is not \"harbor  HH:MM  ▌ …\" without a box: %q", rows)
	}
}
