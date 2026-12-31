package deck

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/havluma/carrier/msg"
)

func look22Line(vessel, id string, at time.Time, text string) News {
	return News{Voice: &Voice{Vessel: vessel, Name: "harbor·laptop", ID: id, Line: msg.Voice{Time: at, Message: msg.Message{Kind: msg.Tell, From: "harbor", To: "captain", About: "re: 1", Text: text}}}}
}

// look-22 (bug A): a tide hands the harbors' last line ids over, not a time. The console
// before took up to id 11; the new one draws what came after (12, written during the swap,
// 20 s before its start: it was lost), and not 11 again (written in the second it started:
// it was drawn twice).
func TestTideHandsOverByID(t *testing.T) {
	hand := filepath.Join(t.TempDir(), "deck-hand")
	t.Setenv(resumedEnv, "")
	old := New(Config{HandFile: hand})
	old.attach(&bytes.Buffer{}, 100)
	old.start()
	old.onNews([]News{look22Line("harbor", "10", time.Now(), "TEN"), look22Line("harbor", "11", time.Now(), "ELEVEN")})
	old.restart = true
	old.stop()
	if b, _ := os.ReadFile(hand); !strings.Contains(string(b), `"harbor":"11"`) {
		t.Fatalf("the hand-over file has %q", b)
	}

	var buf bytes.Buffer
	m := New(Config{Last: 40, HandFile: hand})
	m.attach(&buf, 100)
	m.start()
	s := m.started.Truncate(time.Second)
	m.onNews([]News{
		look22Line("harbor", "10", s.Add(-30*time.Second), "OLD TEN"),
		look22Line("harbor", "11", s, "OLD ELEVEN"),
		look22Line("harbor", "12", s.Add(-20*time.Second), "SWAP LINE"),
	})
	all := strip(buf.String())
	if strings.Contains(all, "OLD") {
		t.Errorf("a line the console before drew is drawn again:\n%s", all)
	}
	if strings.Count(all, "SWAP LINE") != 1 {
		t.Errorf("the line written during the swap is not drawn once:\n%s", all)
	}
}

// look-22 (bug B): a resumed deck keeps the lines from before the tide (not drawn again, of
// every vessel), so a full redraw (F2, F3), which wipes the screen and prints the stream again, has them.
func TestResizeAfterTideKeepsOldRows(t *testing.T) {
	t.Setenv(resumedEnv, "1")
	var buf bytes.Buffer
	m := New(Config{Last: 40})
	m.attach(&buf, 100)
	m.start()
	before := m.started.Add(-20 * time.Second)
	m.onNews([]News{
		look22Line("harbor", "10", before, "OLD ANSWER"),
		{Voice: &Voice{Vessel: "island", Line: msg.Voice{Time: before, Message: msg.Message{Kind: msg.Tell, From: "island", To: "harbor", Text: "OLD ISLAND"}}}},
	})
	if all := strip(buf.String()); strings.Contains(all, "OLD") {
		t.Fatalf("an old line is drawn again after the tide:\n%s", all)
	}
	m.r.W = 80
	m.redraw("view")
	all := strip(buf.String())
	for _, s := range []string{"OLD ANSWER", "OLD ISLAND"} {
		if strings.Count(all, s) != 1 {
			t.Errorf("%s not redrawn once by the full redraw:\n%s", s, all)
		}
	}
}

// look-22: a harbor turn that runs does not hold the tide (the console after goes on by id).
func TestTideSwapsWhileATurnRuns(t *testing.T) {
	m, applied := tideModel("0.9.9", "")
	m.lastKey = time.Now().Add(-2 * time.Minute)
	m.turns = []*turn{{}}
	m.tideStart()
	_ = wait(t, m)
	if *applied != 1 {
		t.Errorf("applied %d times", *applied)
	}
}
