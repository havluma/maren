package deck

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/havluma/carrier/msg"
	"github.com/havluma/carrier/term"
)

// A view is a filter over every line held: going round all views and back to "all" shows
// every line the deck holds, also the many lines from before a tide (a resumed deck).
func TestViewCycleKeepsAllLines(t *testing.T) {
	const old, fresh = 100, 30
	t.Setenv(resumedEnv, "1")
	var buf bytes.Buffer
	m := New(Config{})
	m.attach(&buf, 100)
	m.start()
	line := func(at time.Time, text string) News {
		return News{Voice: &Voice{Vessel: "island", Line: msg.Voice{Time: at, Message: msg.Message{Kind: msg.Tell, From: "captain", To: "island", Text: text}}}}
	}
	for i := 0; i < old; i++ {
		m.onNews([]News{line(earlierToday(m.started, time.Hour-time.Duration(i)*time.Second), fmt.Sprintf("OLDLINE-%03d", i))})
	}
	for i := 0; i < fresh; i++ {
		m.onNews([]News{line(m.started.Add(time.Second), fmt.Sprintf("NEWLINE-%03d", i))})
	}
	for i := 0; i < len(views); i++ {
		m.onEvent(term.F(2, 0))
	}
	if views[m.view].name != "all" {
		t.Fatalf("back round on %q, want all", views[m.view].name)
	}
	all := strip(m.restream())
	for i := 0; i < old; i++ {
		if !strings.Contains(all, fmt.Sprintf("OLDLINE-%03d", i)) {
			t.Fatalf("view all lost held line OLDLINE-%03d (and maybe more)", i)
		}
	}
	for i := 0; i < fresh; i++ {
		if !strings.Contains(all, fmt.Sprintf("NEWLINE-%03d", i)) {
			t.Fatalf("view all lost NEWLINE-%03d", i)
		}
	}
}
