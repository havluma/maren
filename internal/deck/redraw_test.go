package deck

import (
	"strings"
	"testing"
	"time"

	"github.com/havluma/carrier/msg"
)

// look-9: a live answer and a line with an older time are both appended at the bottom, in
// arrival order: zero rows printed again (no wiped screen).
func TestLook9LinesAppendNoReprint(t *testing.T) {
	_, buf, push := slice3Model()
	now := time.Now()
	push(slice3Voice("harbor", "harbor·laptop", now, msg.Message{Kind: msg.Words, From: "harbor", About: "turn · re: 7", Text: "DRAFT\n"}))
	push(slice3Voice("harbor", "harbor·laptop", now.Add(-3*time.Second), msg.Message{Kind: msg.Tell, From: "harbor", To: "captain", About: "re: 7", Text: "ANSWER"}))
	push(slice3Voice("harbor·vant", "", now.Add(-10*time.Second), msg.Message{Kind: msg.Made, From: "harbor·vant", About: "turn", Text: "OLDER"}))
	if strings.Contains(buf.String(), "\x1b[3J") {
		t.Fatalf("rows printed again")
	}
	got, last := strip(buf.String()), -1
	for _, w := range []string{"DRAFT", "ANSWER", "OLDER"} {
		if i := strings.Index(got, w); i <= last {
			t.Fatalf("%s missing or not appended in arrival order:\n%s", w, got)
		} else {
			last = i
		}
	}
}
