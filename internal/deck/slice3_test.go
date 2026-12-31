package deck

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/havluma/carrier/msg"
)

func slice3Model() (*Model, *bytes.Buffer, func(News)) {
	var buf bytes.Buffer
	m := New(Config{Person: "Ada"})
	m.attach(&buf, 100)
	m.started = time.Now().Add(-time.Hour)
	return m, &buf, func(n News) { m.onNews([]News{n}) }
}

func slice3Voice(vessel, name string, at time.Time, mm msg.Message) News {
	return News{Voice: &Voice{Vessel: vessel, Name: name, Line: msg.Voice{Time: at, Message: mm}}}
}

// Each harbor's header says its name in the collective: the laptop's "harbor" lines are
// harbor·laptop's, a sibling named harbor-vant is harbor·vant; an answer to the captain is bare "harbor" (look-14).
func TestSlice3HarborsByTheirCollectiveName(t *testing.T) {
	m, _, push := slice3Model()
	at := time.Now()
	push(slice3Voice("harbor", "harbor·laptop", at, msg.Message{Kind: msg.Tell, From: "harbor", To: "captain", Text: "an answer"}))
	push(slice3Voice("harbor", "harbor·laptop", at, msg.Message{Kind: msg.Tell, From: "harbor", To: "harbor-vant", Text: "to vant"}))
	got := strip(m.restream())
	if strings.Count(got, "harbor·laptop") != 1 || !strings.Contains(got, "harbor·laptop ▸ harbor·vant") || !strings.Contains(got, "\nharbor  ") {
		t.Errorf("not by their collective names:\n%s", got)
	}
}

// look-4 (the captain, 26 Nov 11:38): no swap. A turn's words stay, dim, headed "draft".
func TestLook4DraftStays(t *testing.T) {
	m, _, push := slice3Model()
	at := time.Now()
	push(slice3Voice("harbor", "harbor·laptop", at, msg.Message{Kind: msg.Words, From: "harbor", About: "turn · re: 7", Text: "thinking it over\n"}))
	push(slice3Voice("harbor", "harbor·laptop", at.Add(time.Second), msg.Message{Kind: msg.Tell, From: "harbor", To: "captain", About: "re: 7", Text: "The answer."}))
	got := strip(m.restream())
	if !strings.Contains(got, "thinking it over") || !strings.Contains(got, "draft") {
		t.Errorf("the draft did not stay:\n%s", got)
	}
}

// The answer and a made are blocks of their own below the words, printed without a redraw.
func TestLook4AnswerAndMadeBelowNoRedraw(t *testing.T) {
	m, buf, push := slice3Model()
	at := time.Now()
	push(slice3Voice("harbor", "", at, msg.Message{Kind: msg.Words, From: "harbor", About: "turn · re: 7", Text: "W-ONE\n"}))
	push(slice3Voice("harbor", "", at.Add(time.Second), msg.Message{Kind: msg.Tell, From: "harbor", To: "captain", About: "re: 7", Text: "A-ONE"}))
	push(slice3Voice("backend", "", at.Add(2*time.Second), msg.Message{Kind: msg.Words, From: "backend", About: "turn", Text: "W-TWO\n"}))
	push(slice3Voice("backend", "", at.Add(3*time.Second), msg.Message{Kind: msg.Made, From: "backend", About: "turn", Text: "M-TWO"}))
	if strings.Contains(buf.String(), "\x1b[3J") {
		t.Errorf("the stream was printed again: %q", strip(buf.String()))
	}
	got, last := strip(m.restream()), -1
	for _, w := range []string{"W-ONE", "A-ONE", "W-TWO", "M-TWO"} {
		if i := strings.Index(got, w); i <= last {
			t.Fatalf("%s missing or out of order:\n%s", w, got)
		} else {
			last = i
		}
	}
}

// Every header says sender → receiver, by the collective names.
func TestLook4HeadersSayWhoToWho(t *testing.T) {
	m, _, push := slice3Model()
	at := time.Now()
	push(slice3Voice("harbor", "harbor·laptop", at, msg.Message{Kind: msg.Tell, From: "harbor", To: "captain", About: "re: 7", Text: "an answer"}))
	push(slice3Voice("harbor·vant", "", at, msg.Message{Kind: msg.Tell, From: "harbor·vant", To: "harbor-laptop", Text: "from vant"}))
	push(slice3Voice("backend", "", at, msg.Message{Kind: msg.Tell, From: "backend", To: "harbor·laptop", Text: "from backend"}))
	got := strip(m.restream())
	for _, w := range []string{"\nharbor  ", "harbor·vant ▸ harbor·laptop", "backend ▸ harbor·laptop"} { // the answer to the captain: bare, as the captain's words; vessel to vessel a lane
		if !strings.Contains(got, w) {
			t.Errorf("no %q:\n%s", w, got)
		}
	}
}

// A sibling's words in a harbor's voice (oneflow: vant gets the laptop's) are a block of their
// own: never glued to the harbor's own unfinished line of the same turn (since look-15 not drawn
// at all: the console shows each home's own voice).
func TestSiblingWordsNotGluedToOwn(t *testing.T) {
	m, _, push := slice3Model()
	at := time.Now()
	push(slice3Voice("harbor", "", at, msg.Message{Kind: msg.Words, From: "harbor", About: "turn", Text: "OWN-HALF"}))
	push(slice3Voice("harbor", "", at, msg.Message{Kind: msg.Words, From: "harbor·laptop", About: "turn", Text: "LAPTOP\n"}))
	if got := strip(m.restream()); strings.Contains(got, "OWN-HALFLAPTOP") || strings.Contains(got, "LAPTOP") {
		t.Errorf("a sibling's words glued to the harbor's own:\n%s", got)
	}
}

// Nothing hides words: those of a turn that come after its answer (as the harbor writes
// them since 26 Nov) are shown too.
func TestLook4WordsAfterTheirAnswerStay(t *testing.T) {
	m, _, push := slice3Model()
	at := time.Now()
	push(slice3Voice("harbor", "", at, msg.Message{Kind: msg.Tell, From: "harbor", To: "captain", About: "re: 7", Text: "The answer."}))
	push(slice3Voice("harbor", "", at.Add(time.Second), msg.Message{Kind: msg.Words, From: "harbor", About: "turn · re: 7", Text: "AFTER-IT\n"}))
	if got := strip(m.restream()); !strings.Contains(got, "AFTER-IT") {
		t.Errorf("words after their answer are hidden:\n%s", got)
	}
}
