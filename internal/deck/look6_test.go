package deck

import (
	"strings"
	"testing"
	"time"

	"github.com/havluma/carrier/msg"
)

// look-6: a live line of each kind is drawn in the captain's chosen look (Chosen "AAABAB"), its
// kind known without colour by the look's label or mark.
func TestLook6LiveKindsInChosenLooks(t *testing.T) {
	m, _, push := slice3Model()
	at := time.Now()
	m.send("WORDS")
	push(slice3Voice("harbor", "harbor·laptop", at, msg.Message{Kind: msg.Tell, From: "harbor", To: "captain", Text: "ANSWER"}))
	push(slice3Voice("harbor", "harbor·laptop", at, msg.Message{Kind: msg.Tell, From: "harbor", To: "harbor-vant", Text: "TALK"}))
	push(slice3Voice("harbor", "harbor·laptop", at, msg.Message{Kind: msg.Words, From: "harbor", About: "turn", Text: "DRAFT\n"}))
	push(slice3Voice("backend", "", at, msg.Message{Kind: msg.Ask, From: "backend", To: "captain", About: "scope", Text: "QUESTION"}))
	m.printEvents([]SeaEvent{{At: at, Who: "island-3", What: "woke"}})
	got := strip(m.restream())
	for _, want := range []string{"\nada  ", "\n▌ WORDS", "question", "\nharbor  ", "\n▌ ANSWER", "\n    harbor·laptop ▸ harbor·vant: TALK", "tell", // look slice 2: a lane
		"\nharbor·laptop", "~ draft", "\nDRAFT", "\n▌ ? backend → captain", "question · ask · scope", "\n▌ QUESTION", "\nisland-3 → Ada", "news", "woke"} { // look-11: chatter is plain
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
	if !strings.Contains(got, "WORDS") {
		t.Errorf("the captain's words are not there:\n%s", got)
	}
}
