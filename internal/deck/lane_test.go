package deck

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/havluma/carrier/msg"
)

// Console look slice 2, the vessel lane: talk between vessels is a side lane, every row indented
// 4 columns, its text dim, its head "sender ▸ receiver: text", each name in its own colour; the captain's
// words and the harbor's answer to him stay full width, at column 0. Nothing is cut with "…".
func TestVesselTalkInALane(t *testing.T) {
	const w = 100 // no margin: the column starts at column 0
	var buf bytes.Buffer
	m := New(Config{})
	m.attach(&buf, w)
	at := time.Now()
	say := func(id, from, to string, k msg.Kind, text string) News {
		return News{Voice: &Voice{Vessel: "harbor", ID: id, Line: msg.Voice{Time: at, Message: msg.Message{Kind: k, From: from, To: to, Text: text}}}}
	}
	tell := "TELLSTART " + strings.Repeat("the shop-api gets the ledger now ", 6) + "TELLEND"
	m.onNews([]News{
		say("1", "captain", "harbor", msg.Tell, "PERSONWORDS"),
		say("2", "harbor", "captain", msg.Done, "HARBORANSWER"),
		say("3", "harbor", "shop-api", msg.Tell, tell),
	})
	m.flush()
	raw := strings.Split(buf.String(), "\n")
	rowAt := func(s string) (int, string) {
		for i, r := range raw {
			if p := strings.TrimRight(strings.TrimLeft(strip(r), "\r"), " \r"); strings.Contains(p, s) {
				return i, p
			}
		}
		t.Fatalf("no row holds %q in the frame:\n%s", s, strip(buf.String()))
		return 0, ""
	}
	for _, s := range []string{"▌ PERSONWORDS", "▌ HARBORANSWER"} {
		if _, r := rowAt(s); !strings.HasPrefix(r, s) {
			t.Errorf("the captain's talk not at column 0: %q", r)
		}
	}
	first, head := rowAt("TELLSTART")
	last, _ := rowAt("TELLEND")
	if !strings.HasPrefix(head, "    harbor ▸ shop-api: TELLSTART") {
		t.Errorf("the tell's head is not \"    harbor ▸ shop-api: text\": %q", head)
	}
	s := styles(w+1, false)
	if h := raw[first]; !strings.Contains(h, s.fg(voice("harbor"))+"mharbor") || !strings.Contains(h, s.fg(voice("shop-api"))+"mshop-api") {
		t.Errorf("the names are not each in its own colour: %q", h)
	}
	if last <= first {
		t.Fatalf("the tell did not wrap (rows %d..%d)", first, last)
	}
	var got []string
	for i := first; i <= last; i++ {
		r := strings.TrimRight(strings.TrimLeft(strip(raw[i]), "\r"), " \r")
		if !strings.HasPrefix(r, "    ") || r[4] == ' ' {
			t.Errorf("tell row %d not indented 4: %q", i, r)
		}
		if !strings.Contains(raw[i], "\x1b["+"2"+"m") {
			t.Errorf("tell row %d not dim: %q", i, raw[i])
		}
		if strings.Contains(r, "…") {
			t.Errorf("tell row %d cut with …: %q", i, r)
		}
		got = append(got, strings.TrimSpace(r))
	}
	if j := strings.Join(got, " "); strings.TrimPrefix(j, "harbor ▸ shop-api: ") != tell {
		t.Errorf("the tell is not there word for word:\n got %q\nwant %q", j, tell)
	}
}
