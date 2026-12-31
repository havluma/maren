package deck

import (
	"strings"
	"testing"
	"time"

	"github.com/havluma/carrier/msg"
)

// look2a: the accent band is for what waits on the captain; the harbor's answer to him (re: …) has none.
func TestLook2aNoBandOnAnAnswer(t *testing.T) {
	m, _, push := slice3Model()
	at := time.Now()
	push(slice3Voice("harbor", "harbor·laptop", at, msg.Message{Kind: msg.Tell, From: "harbor", To: "captain", About: "re: 7", Text: "ANSWER"}))
	push(slice3Voice("backend", "", at, msg.Message{Kind: msg.Ask, From: "backend", To: "captain", Text: "QUESTION"}))
	b := bands(m)
	if len(b) != 1 || !strings.Contains(strip(b[0]), "question") {
		t.Errorf("want one band, on the question only: %q", b)
	}
	if got := strip(m.restream()); !strings.Contains(got, "\nharbor  ") || !strings.Contains(got, "▌ ANSWER") {
		t.Errorf("the answer is not shown:\n%s", got)
	}
}

// look2a: a draft that only repeats the block just above it is folded; any other draft stays.
func TestLook2aDraftRepeatingTheAnswerFolds(t *testing.T) {
	m, _, push := slice3Model()
	at := time.Now()
	push(slice3Voice("harbor", "harbor·laptop", at, msg.Message{Kind: msg.Tell, From: "harbor", To: "captain", About: "re: 7", Text: "the same words"}))
	push(slice3Voice("harbor", "harbor·laptop", at, msg.Message{Kind: msg.Words, From: "harbor", About: "turn", Text: "  the same words \n"}))
	push(slice3Voice("harbor", "harbor·laptop", at, msg.Message{Kind: msg.Words, From: "harbor", About: "turn2", Text: "OTHER\n"}))
	got := strip(m.restream())
	if n := strings.Count(got, "the same words"); n != 1 {
		t.Errorf("the answer's words %d times, want once:\n%s", n, got)
	}
	if strings.Count(got, "~ draft") != 1 || !strings.Contains(got, "OTHER") {
		t.Errorf("the other draft is not shown:\n%s", got)
	}
}
