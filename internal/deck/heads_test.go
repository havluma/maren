package deck

import (
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/havluma/carrier/msg"
)

// Every block of the stream starts with the same head: "<who> → <whom>  <time>  <type>"; the captain's own and the harbor's answer to him just "<who>  <time>".
func TestEveryKindHasTheSameHead(t *testing.T) {
	m, _, push := slice3Model()
	at := time.Now()
	m.send("WORDS")
	push(slice3Voice("harbor", "harbor·laptop", at, msg.Message{Kind: msg.Tell, From: "harbor", To: "captain", Text: "ANSWER"}))
	push(slice3Voice("harbor", "harbor·laptop", at, msg.Message{Kind: msg.Tell, From: "harbor", To: "harbor-vant", Text: "TALK"}))
	push(slice3Voice("harbor", "harbor·laptop", at, msg.Message{Kind: msg.Words, From: "harbor", About: "turn", Text: "DRAFT\n"}))
	push(slice3Voice("backend", "", at, msg.Message{Kind: msg.Made, From: "backend", About: "turn", Text: "MADE"}))
	m.printEvents([]SeaEvent{{At: at, Who: "island-3", What: "woke", Detail: "NEWS"}})
	m.takeLive(Sea{Live: []LiveItem{{Key: "d", Deckhand: true, Name: "stream-look", Since: at.Add(-time.Minute), Done: true, OK: true, Took: time.Minute, Result: "REPORT"}}})
	got := strip(m.restream())
	for _, want := range []string{"(^|\n)ada  \\d\\d:\\d\\d\n", "(^|\n)harbor  \\d\\d:\\d\\d *\n▌ ANSWER", "\n    \\d\\d:\\d\\d  tell\n    harbor·laptop ▸ harbor·vant: TALK", // look slice 2: vessel to vessel, a lane
		"harbor·laptop  \\d\\d:\\d\\d  ~ draft", "island-3 → Ada  \\d\\d:\\d\\d  news", "stream-look → harbor  \\d\\d:\\d\\d  report", "backend  \\d\\d:\\d\\d  report"} {
		if !regexp.MustCompile(want).MatchString(got) {
			t.Errorf("no head %q in:\n%s", strings.ReplaceAll(want, "\\d\\d:\\d\\d", "<time>"), got)
		}
	}
}
