package deck

import (
	"strings"
	"testing"
	"time"

	"github.com/havluma/carrier/msg"
)

// look2b: a turn's report that repeats its draft just above it shows its head only, no body twice.
func TestLook2bReportRepeatingTheDraftHeadOnly(t *testing.T) {
	m, buf, push := slice3Model()
	at := time.Now()
	push(slice3Voice("a", "", at, msg.Message{Kind: msg.Words, From: "a", About: "turn", Text: "⌛ a: x\n"}))
	push(slice3Voice("a", "", at, msg.Message{Kind: msg.Made, From: "a", About: "turn", Text: "⌛ a: x"}))
	for _, got := range []string{strip(buf.String()), strip(m.restream())} {
		if n := strings.Count(got, "⌛ a: x"); n != 1 {
			t.Errorf("the text %d times, want once:\n%s", n, got)
		}
		if !strings.Contains(got, "report") || !strings.Contains(got, "↑ same as draft") {
			t.Errorf("no report head:\n%s", got)
		}
	}
}

// look2b: a report with other words than the draft: both shown whole.
func TestLook2bReportOtherThanTheDraftBoth(t *testing.T) {
	m, buf, push := slice3Model()
	at := time.Now()
	push(slice3Voice("a", "", at, msg.Message{Kind: msg.Words, From: "a", About: "turn", Text: "⌛ a: x\n"}))
	push(slice3Voice("a", "", at, msg.Message{Kind: msg.Made, From: "a", About: "turn", Text: "⌛ a: y"}))
	for _, got := range []string{strip(buf.String()), strip(m.restream())} {
		if !strings.Contains(got, "⌛ a: x") || !strings.Contains(got, "⌛ a: y") || strings.Contains(got, "same as draft") {
			t.Errorf("want both whole:\n%s", got)
		}
	}
}
