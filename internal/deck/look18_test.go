package deck

import (
	"strings"
	"testing"
	"time"
)

// look-18: the rows of what runs follow the view: "all" shows what a vessel thinks over, from
// "no drafts" on only its name and how long it runs, and "only chat" one line of how many work.
func TestLiveRowsFollowTheView(t *testing.T) {
	m := New(Config{})
	m.attach(&buffer{}, 100)
	m.h = 40
	m.live = []LiveItem{
		{Key: "a", Name: "gull", Vessel: true, What: "thinks over: SECRET-CHORE", Step: "SECRET-STEP", Since: time.Now().Add(-3 * time.Minute)},
		{Key: "b", Name: "tern", Deckhand: true, What: "thinks over: OTHER-CHORE", Since: time.Now()},
	}
	for i, v := range views {
		for m.view != i {
			m.nextView()
		}
		live, _ := m.above()
		got := strip(strings.Join(live, "\n"))
		thinks := strings.Contains(got, "SECRET-CHORE") || strings.Contains(got, "SECRET-STEP") || strings.Contains(got, "OTHER-CHORE")
		names := strings.Contains(got, "gull") && strings.Contains(got, "tern") && strings.Contains(got, "running 3m")
		count := strings.Contains(got, "now 2 at work")
		ok := map[string]bool{"all": thinks && names, "no drafts": !thinks && names, "chat + vessels": !thinks && names, "only chat": !thinks && !names && count}[v.name]
		if !ok {
			t.Errorf("view %q shows:\n%s", v.name, got)
		}
	}
}
