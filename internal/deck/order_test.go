package deck

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/havluma/carrier/msg"
)

// A start's replay is sorted by time once, before it is drawn; vant's replay, coming after
// the laptop's, is appended below it (look-9). A start keeps only the last Last old ones.
func TestReplaySortedOnceThenAppended(t *testing.T) {
	var buf bytes.Buffer
	m := New(Config{Last: 3})
	m.attach(&buf, 100)
	day := time.Date(2026, 11, 26, 0, 0, 0, 0, time.Local)
	m.started = day.Add(8 * time.Hour)
	line := func(vessel string, hm time.Duration, text string) News {
		return News{Voice: &Voice{Vessel: vessel, Line: msg.Voice{Time: day.Add(hm), Message: msg.Message{Kind: msg.Made, From: "harbor", About: "turn", Text: text}}}}
	}
	m.onNews([]News{line("harbor", 90*time.Minute, "AT-0130"), line("harbor", 7*time.Hour+55*time.Minute, "AT-0755")})
	m.onNews([]News{line("harbor·vant", 99*time.Minute, "AT-0139"), line("harbor·vant", 60*time.Minute, "AT-0100"), line("harbor·vant", 7*time.Hour+56*time.Minute, "AT-0756")})
	got := strip(m.restream())
	last := -1
	for _, w := range []string{"AT-0130", "AT-0755", "AT-0756"} {
		i := strings.Index(got, w)
		if i < last {
			t.Fatalf("%s out of time order:\n%s", w, got)
		}
		last = i
	}
	if strings.Contains(got, "AT-0100") || strings.Contains(got, "AT-0139") {
		t.Errorf("more than the last 3 old lines:\n%s", got)
	}
}
