package deck

import (
	"strings"
	"testing"
	"time"

	"github.com/havluma/carrier/term"
)

// Ranking the live stream: act on loud, routine quiet, answers roomy, talk compact.

func TestRankActOnHasBar(t *testing.T) {
	at, r := time.Now(), renderer{W: 100}
	for name, rows := range map[string][]string{
		"⌛ captain talk": plain(liveTalk(r, "harbor·vant", "harbor·vant → harbor·laptop", "tell", at, at, "PR is green; ⌛ captain to merge")),
		"question":       plain(liveQuestion(r, "harbor → captain", "ask", at, at, "merge now?")),
	} {
		for _, row := range rows[1:] {
			if !strings.HasPrefix(strip(row), "▌ ") {
				t.Errorf("%s: row without the act-on bar: %q", name, strip(row))
			}
		}
		if !strings.Contains(rows[1], styles(100, false).fg(orange)) {
			t.Errorf("%s: head without the accent colour: %q", name, rows[1])
		}
	}
}

// "⌛captain" without the space is act-on too.
func TestRankActOnNoSpace(t *testing.T) {
	at := time.Now()
	rows := plain(liveTalk(renderer{W: 100}, "harbor·vant", "harbor·vant → harbor·laptop", "tell", at, at, "⌛captain merge"))
	if len(rows) < 2 {
		t.Fatalf("too few rows: %q", rows)
	}
	for _, row := range rows[1:] {
		if !strings.HasPrefix(strip(row), "▌ ") {
			t.Errorf("row without the act-on bar: %q", strip(row))
		}
	}
}

func TestRankEventIsFaint(t *testing.T) {
	at := time.Now()
	rows := liveEvent(renderer{W: 100}, "Ada", SeaEvent{At: at, Who: "deckhand rank", What: "started", Detail: "slice rank"}, at)
	faint := "\x1b[" + term.Dim + ";" + styles(100, false).fg(grey) + "m"
	if len(rows) < 3 || !strings.Contains(rows[2], faint+"started · slice rank") {
		t.Errorf("event line not faint grey or not whole: %q", rows)
	}
	if !strings.Contains(rows[1], faint) {
		t.Errorf("event head not faint: %q", rows[1])
	}
}

func TestRankAnswerIsRoomy(t *testing.T) {
	at := time.Now()
	rows := liveReply(renderer{W: 100}, "Ada", "harbor", at, at, "one\n\ntwo")
	if len(rows) < 4 || rows[0] != "" || rows[1] == "" || rows[len(rows)-1] == "" {
		t.Errorf("answer without one blank row above and its box last (the next block brings the row below): %q", rows)
	}
}

// An answer then talk, joined as the console joins its blocks: one blank row above the answer,
// one below it, never two blank rows in a row.
func TestRankAnswerOneBlankRow(t *testing.T) {
	at := time.Now()
	for _, w := range []int{60, 100, 140} {
		r := renderer{W: w}
		answer := liveReply(r, "Ada", "harbor", at, at, "one\n\ntwo")
		blocks := [][]string{
			liveEvent(r, "Ada", SeaEvent{At: at, Who: "deckhand rank", What: "started"}, at),
			answer,
			liveTalk(r, "harbor·laptop", "harbor·laptop → harbor·vant", "talk", at, at, "on it"),
		}
		var joined []string
		for _, b := range blocks {
			joined = append(joined, strings.Join(b, "\n"))
		}
		rows := strings.Split(strip(strings.Join(joined, "\n")), "\n")
		for i := 1; i < len(rows); i++ {
			if strings.TrimSpace(rows[i-1]) == "" && strings.TrimSpace(rows[i]) == "" {
				t.Fatalf("W=%d: two blank rows in a row at %d:\n%s", w, i, strings.Join(rows, "\n"))
			}
		}
		first := len(blocks[0]) // the answer's rows start here
		last := first + len(answer) - 1
		if strings.TrimSpace(rows[first]) != "" || strings.TrimSpace(rows[first+1]) == "" ||
			strings.TrimSpace(rows[last]) == "" || strings.TrimSpace(rows[last+1]) != "" || strings.TrimSpace(rows[last+2]) == "" {
			t.Errorf("W=%d: not one blank row above and below the answer:\n%s", w, strings.Join(rows, "\n"))
		}
	}
}

// On a light terminal the routine line is grey without dim (dim grey fades into white).
func TestRankEventReadableOnLight(t *testing.T) {
	at := time.Now()
	rows := liveEvent(renderer{W: 100, Light: true}, "Ada", SeaEvent{At: at, Who: "deckhand rank", What: "started"}, at)
	if want := "\x1b[" + styles(100, true).fg(grey) + "mstarted"; len(rows) < 3 || !strings.Contains(rows[2], want) {
		t.Errorf("light event line not plain grey: %q", rows)
	}
}

func TestRankTalkUnchanged(t *testing.T) {
	at := time.Date(2026, 12, 3, 11, 42, 0, 0, time.Local)
	rows := plain(liveTalk(renderer{W: 100}, "harbor·vant", "harbor·vant → harbor·laptop", "tell", at, at, "on it; the oar is cloning now."))
	got := strip(strings.Join(rows, "\n"))
	if want := "\n    11:42  tell\n    harbor·vant ▸ harbor·laptop: on it; the oar is cloning now."; got != want || strings.Contains(strings.Join(rows, ""), "▌") { // look slice 2: a lane
		t.Errorf("talk changed:\n%q\nwant\n%q", got, want)
	}
}
