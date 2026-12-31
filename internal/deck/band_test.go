package deck

import (
	"io"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/havluma/carrier/msg"
	"github.com/havluma/carrier/term"
	"github.com/havluma/carrier/width"
)

var bgRe = regexp.MustCompile(`\x1b\[48;5;(\d+)m`)

// bands are the pane's rows that carry a background.
func bands(m *Model) []string {
	m.restream()
	var out []string
	for _, r := range m.pane.Window(1000) {
		if bgRe.MatchString(r) {
			out = append(out, r)
		}
	}
	return out
}

// accentModel is a console w wide with one block that needs the captain, its head marked for the band (not in the gutter).
func accentModel(w int) *Model {
	m := New(Config{})
	m.attach(io.Discard, w)
	m.print(func(renderer) []string {
		return []string{"", mark("ask", "harbor → Ada  "+term.Paint("13:00  answer", term.Dim)), "hello"}
	})
	return m
}

// The band of a head covers the text column (the margin stays plain); in F3 full width it covers the row.
func TestHeadBandIsColumnWide(t *testing.T) {
	m := accentModel(200)
	_, pad := m.colR()
	b := bands(m)
	if len(b) != 1 || pad == "" {
		t.Fatalf("%d bands, margin %q", len(b), pad)
	}
	if !strings.HasPrefix(b[0], pad+"\x1b[48;5;") || width.String(b[0])-len(pad) != colW {
		t.Errorf("middle view: band of %d columns after a margin of %d, want %d: %q", width.String(b[0])-len(pad), len(pad), colW, b[0])
	}
	m.onEvent(term.F(3, 0))
	if b = bands(m); len(b) != 1 || width.String(b[0]) != 200 || !strings.HasPrefix(b[0], "\x1b[48;5;") {
		t.Errorf("F3 full: %q, want one band of 200 columns from the left edge", b)
	}
}

// One accent: only what needs the captain (a question to him) has a band; the harbor's answer without "re:" draws like a reply, no band.
func TestHeadBandOnlyForPerson(t *testing.T) {
	m, _, push := slice3Model()
	at := time.Now()
	m.send("WORDS")
	push(slice3Voice("harbor", "harbor·laptop", at, msg.Message{Kind: msg.Tell, From: "harbor", To: "captain", Text: "ANSWER"}))
	push(slice3Voice("backend", "", at, msg.Message{Kind: msg.Ask, From: "backend", To: "captain", Text: "QUESTION"}))
	push(slice3Voice("harbor", "harbor·laptop", at, msg.Message{Kind: msg.Tell, From: "harbor", To: "harbor-vant", Text: "INNER"}))
	push(slice3Voice("backend", "", at, msg.Message{Kind: msg.Tell, From: "backend", To: "harbor", Text: "VESSEL"}))
	push(slice3Voice("backend", "", at, msg.Message{Kind: msg.Made, From: "backend", About: "turn", Text: "MADE"}))
	push(slice3Voice("harbor", "harbor·laptop", at, msg.Message{Kind: msg.Words, From: "harbor", About: "turn", Text: "DRAFT\n"}))
	got := map[string]bool{}
	for _, r := range bands(m) {
		got[bgRe.FindStringSubmatch(r)[1]] = true
		if s := strip(r); !strings.Contains(s, "question") {
			t.Errorf("a band on a head that does not need the captain: %q", s)
		}
	}
	if len(got) != 1 || len(bands(m)) != 1 {
		t.Errorf("want 1 band (the question), got %d of %v", len(bands(m)), got)
	}
}

// On the accent band the time and kind are a light grey, not faint (faint is nearly invisible there).
func TestHeadBandTimeKindReadable(t *testing.T) {
	for _, r := range bands(accentModel(100)) {
		if strings.Contains(r, "\x1b[2m") || !strings.Contains(r, "38;5;252") {
			t.Errorf("answer head: want light 38;5;252 and no faint: %q", r)
		}
		return
	}
	t.Error("no answer band")
}

// A row after a blank row is not a head just for that.
func TestNoBandOnABodyRowAfterABlankRow(t *testing.T) {
	m := New(Config{})
	m.attach(io.Discard, 100)
	m.print(func(renderer) []string { return []string{"", "plain row"} })
	if b := bands(m); len(b) != 0 {
		t.Errorf("a band on a row that is no head: %q", b)
	}
}
