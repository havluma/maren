package deck

import (
	"strings"
	"testing"
	"time"
)

// look-14: the harbor is one voice, many homes: an answer to the captain from any home says
// "harbor", no accent band (amber = needs you only); talk between the homes keeps their names.
func TestLook14AnswersOneHarbor(t *testing.T) {
	r, at := renderer{W: 100}, time.Now()
	lap, vnt := liveReply(r, "Ada", "harbor·laptop", at, at, "x"), liveReply(r, "Ada", "harbor·vant", at, at, "x")
	if strings.Join(lap, "\n") != strings.Join(vnt, "\n") {
		t.Errorf("answers from laptop and vant differ:\n%q\n%q", lap, vnt)
	}
	if h := vnt[1]; !strings.Contains(h, "mharbor\x1b") || strings.Contains(h, "vant") || strings.Contains(h, "╭") {
		t.Errorf("the answer is not harbor: %q", h)
	}
	noAccentBand(t, vnt)
	if h := strings.Join(liveTalk(r, "harbor·vant", "harbor·vant → harbor·laptop", "tell", at, at, "x"), "\n"); !strings.Contains(h, "harbor·vant") || !strings.Contains(h, "harbor·laptop") {
		t.Errorf("a tell between homes lost its name: %q", h)
	}
}
