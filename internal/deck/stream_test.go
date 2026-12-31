package deck

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/havluma/carrier/msg"
)

func arrival(at time.Time) func(id string, kind msg.Kind, from, to, about, text string) News {
	return func(id string, kind msg.Kind, from, to, about, text string) News {
		return News{Voice: &Voice{Vessel: "harbor", Name: "harbor·laptop", ID: id, Line: msg.Voice{Time: at, Message: msg.Message{Kind: kind, From: from, To: to, About: about, Text: text}}}}
	}
}

// One stream in arrival order: the captain's own message (from another place) has its header and stands
// above the draft and the answer it got; the draft is shown where it came.
func TestPersonQuestionShownInPlace(t *testing.T) {
	var buf bytes.Buffer
	m := New(Config{Person: "Ada"})
	m.attach(&buf, 100)
	line := arrival(time.Now())
	m.onNews([]News{
		line("7", msg.Tell, "captain", "harbor", "", "THE QUESTION"),
		line("8", msg.Words, "harbor", "", "turn · re: 7", "THE DRAFT\n"),
		line("9", msg.Tell, "harbor", "captain", "re: 7", "THE ANSWER"),
	})
	all := strip(m.restream())
	q, d, a := strings.Index(all, "THE QUESTION"), strings.Index(all, "THE DRAFT"), strings.Index(all, "THE ANSWER")
	if !(0 <= q && q < d && d < a) || !strings.Contains(all, "ada  ") || strings.Contains(all, "question") {
		t.Errorf("want the captain's words (headed ada, no kind), draft, answer in this order:\n%s", all)
	}
}

// Nothing is hidden: a turn's words after its answer show as they come.
func TestWordsAfterAnswerShown(t *testing.T) {
	m := New(Config{})
	m.attach(&bytes.Buffer{}, 100)
	line := arrival(time.Now())
	m.sent["7"] = true
	m.onNews([]News{
		line("9", msg.Tell, "harbor", "captain", "re: 7", "THE ANSWER"),
		line("10", msg.Words, "harbor", "", "turn · re: 7", "I told the captain CLOSING\n"),
	})
	if all := strip(m.restream()); !strings.Contains(all, "CLOSING") {
		t.Errorf("closing words are hidden:\n%s", all)
	}
}

// A start does not replay an earlier day: its drafts and tells, a tide's start too.
func TestEarlierDaysNotReplayed(t *testing.T) {
	for _, resumed := range []bool{false, true} {
		m := New(Config{})
		m.attach(&bytes.Buffer{}, 100)
		m.started, m.resumed = time.Now(), resumed
		old, today := arrival(m.started.AddDate(0, 0, -2)), arrival(m.started)
		m.onNews([]News{
			old("1", msg.Tell, "captain", "harbor", "", "OLD QUESTION"),
			old("2", msg.Words, "harbor", "", "turn", "OLD DRAFT\n"),
			today("3", msg.Tell, "harbor", "captain", "", "TODAY"),
		})
		all := strip(m.restream())
		if strings.Contains(all, "OLD") || !strings.Contains(all, "TODAY") {
			t.Errorf("resumed=%v: want today's line only:\n%s", resumed, all)
		}
	}
}
