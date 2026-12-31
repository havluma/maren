package deck

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/havluma/carrier/msg"
	"github.com/havluma/carrier/stream"
	"github.com/havluma/carrier/width"
)

// voiceNews is a pushed line of a vessel's voice, as its file has it.
func voiceNews(t *testing.T, vessel string, m msg.Message) News {
	t.Helper()
	v, ok := msg.ParseVoice(msg.FormatVoice(time.Now(), m))
	if !ok {
		t.Fatal("not a voice line")
	}
	return News{Voice: &Voice{Vessel: vessel, Line: v}}
}

// noAccentBand: the whole frame of rows (marks turned into bands as the console draws them) has
// no accent band and no "ask" mark.
func noAccentBand(t *testing.T, rows []string) {
	t.Helper()
	for _, light := range []bool{false, true} {
		frame := strings.Join(gutter(rows, 100, "", band(light)), "\n")
		bg := fmt.Sprintf("\x1b[48;5;%dm", accentBg[map[bool]int{false: 0, true: 1}[light]])
		if strings.Contains(frame, bg) || strings.Contains(strings.Join(rows, "\n"), "\x00ask\x00") {
			t.Errorf("light=%v: an accent band where none belongs:\n%q", light, frame)
		}
	}
}

// A harbor answer to the captain without "re:" draws like a reply: no amber band (amber = needs you only).
func TestHarborAnswerWithoutReHasNoBand(t *testing.T) {
	v := msg.Voice{Time: time.Now(), Message: msg.Message{Kind: msg.Tell, From: "harbor", To: "captain", About: "status", Text: "all green"}}
	rows := voiceBlock(renderer{W: 100}, "Ada", v, "harbor", time.Now(), "")
	noAccentBand(t, rows)
	if s := strip(strings.Join(rows, "\n")); !strings.Contains(s, "▌ all green") {
		t.Errorf("the answer is not drawn as a reply: %q", s)
	}
}

// What a vessel says comes into the stream with its name when it is pushed.
func TestAVesselsVoiceComesInTheStream(t *testing.T) {
	var ch chan News
	x := newFixture(t, func(c *Config) { ch = pushes(c) })
	x.waitFor("tell the harbor")
	ch <- voiceNews(t, "wick", msg.Message{Kind: msg.Need, From: "wick", About: "disk", Text: "C: has 21G free\nthe owner should free space"})
	x.waitFor("the owner should free space")
	v := strip(x.out.String())
	for _, want := range []string{"wick", "question · need · disk", "C: has 21G free"} {
		if !strings.Contains(v, want) {
			t.Errorf("missing %q in\n%s", want, v)
		}
	}
	if !strings.Contains(x.out.String(), "[1;"+styles(100, false).fg(orange)+"m?") { // look-11: a need is marked by an orange ?
		t.Errorf("no orange ?:\n%q", x.out.String())
	}
	// a line of the first format has no name: the vessel's own is used
	first, ok := msg.ParseVoice(time.Now().Format(time.RFC3339) + " learned: the first format")
	if !ok {
		t.Fatal("the first format is not a voice line")
	}
	ch <- News{Voice: &Voice{Vessel: "wick", Line: first}}
	x.waitFor("learned")
	x.leave()
}

// The harbor's own voice (its voice.log, the harbor as a vessel) has a quiet grey head in the
// stream, like every head that does not need the captain.
func TestTheHarborsOwnVoiceHasAQuietHead(t *testing.T) {
	var ch chan News
	x := newFixture(t, func(c *Config) { ch = pushes(c) })
	x.waitFor("tell the harbor")
	ch <- voiceNews(t, "harbor", msg.Message{Kind: msg.Learned, From: "harbor", About: "memory", Text: "Ada sleeps before midnight"})
	x.waitFor("Ada sleeps before midnight")
	var row string
	for _, l := range strings.Split(x.out.String(), "\n") {
		if strings.Contains(l, "learned · memory") {
			row = l
		}
	}
	if row == "" {
		t.Fatalf("no head line in\n%q", x.out.String())
	}
	if !strings.Contains(row, "[38;5;80mharbor") {
		t.Errorf("the harbor's voice has no teal head: %q", row)
	}
	x.leave()
}

// A message is shown whole (nothing cut, nothing summarised), wrapped to the
// width, with sender → receiver when it says who it is for.
func TestVoiceBlockIsWholeAndSaysWhoToWho(t *testing.T) {
	r := renderer{W: 60} // look-6's question head is wider than 50 columns
	var words []string
	for i := 1; i <= 60; i++ {
		words = append(words, fmt.Sprint("w", i))
	}
	long := strings.Join(words, " ")
	v := msg.Voice{Time: time.Now(), Message: msg.Message{Kind: msg.Need, From: "wick", To: "harbor", About: "disk", Text: long}}
	rows := plain(voiceBlock(r, "Ada", v, "wick", time.Now(), ""))
	got := strip(strings.Join(rows, "\n"))
	for _, want := range []string{"wick ▸ harbor", "need · disk"} { // look slice 2: a lane
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "…") || !strings.Contains(got, "w1 ") || !strings.Contains(got, "w60") {
		t.Errorf("the text was cut:\n%s", got)
	}
	for _, row := range rows {
		if n := len([]rune(strip(row))); n > 59 {
			t.Errorf("row too wide (%d): %q", n, row)
		}
	}
}

// Each vessel has a colour of its own for its live rows, the same every time; a block's head is
// quiet grey whoever speaks.
func TestEachVesselHasItsOwnColour(t *testing.T) {
	if vesselColour("deck", false) == vesselColour("sea", false) {
		t.Fatal("deck and sea have the same colour")
	}
	if vesselColour("Deck", true) != vesselColour("deck", true) {
		t.Error("the colour of a name changed")
	}
	seen := map[string]bool{}
	for _, c := range vesselColours {
		for _, other := range []stream.Speaker{spPerson, spHarbor, spIsland, spDeckhand, spSea} {
			if fmt.Sprintf("38;5;%d", c[0]) == other.Colour(false) || fmt.Sprintf("38;5;%d", c[1]) == other.Colour(true) {
				t.Errorf("vessel colour %v is the %s's", c, other.Label())
			}
		}
		if seen[fmt.Sprint(c)] {
			t.Errorf("colour %v twice", c)
		}
		seen[fmt.Sprint(c)] = true
	}
	for _, light := range []bool{false, true} {
		r := renderer{W: 60, Light: light}
		v := msg.Voice{Time: time.Now(), Message: msg.Message{Kind: msg.Tell, From: "sea", To: "deck", Text: "the cmd tests take 11 min"}}
		got := strings.Join(voiceBlock(r, "Ada", v, "sea", time.Now(), ""), "\n")
		if !strings.Contains(got, sgr("38", grey[map[bool]int{false: 0, true: 1}[light]])+"msea") {
			t.Errorf("sea's head (light %v) is not quiet grey: %q", light, got)
		}
	}
}

// The crew that exists now are told apart, in a dark terminal and a light one.
func TestCrewColoursDiffer(t *testing.T) {
	for _, light := range []bool{false, true} {
		seen := map[string]string{}
		for _, n := range []string{"deck", "sea", "crewmaster", "tidy"} {
			c := vesselColour(n, light)
			if o, ok := seen[c]; ok {
				t.Errorf("%s and %s have the same colour %s (light %v)", o, n, c, light)
			}
			seen[c] = n
		}
	}
}

// A learned block is plain under its head "learned" (look-11), wrapped inside the width; a need
// line has a "?" marker in the warning colour.
func TestLearnedIsBoxedAndNeedIsMarked(t *testing.T) {
	var ch chan News
	x := newFixture(t, func(c *Config) { ch = pushes(c) })
	x.waitFor("tell the harbor")
	ch <- voiceNews(t, "wick", msg.Message{Kind: msg.Learned, From: "wick", About: "memory", Text: strings.Repeat("the tide turns late ", 12)})
	ch <- voiceNews(t, "wick", msg.Message{Kind: msg.Need, From: "wick", About: "disk", Text: "free some space"})
	x.waitFor("free some space")
	out := x.out.String()
	v := strip(out)
	for _, want := range []string{"wick  ", "learned · memory", "\nthe tide turns", "\n▌ ? wick", "question · need · disk"} {
		if !strings.Contains(v, want) {
			t.Errorf("missing %q in\n%s", want, v)
		}
	}
	if !strings.Contains(out, "\x1b[1;"+styles(100, false).fg(orange)+"m?") { // look-6: orange ?
		t.Errorf("no marker in the warning colour: %q", out)
	}
	for _, l := range strings.Split(v, "\n") {
		if strings.HasPrefix(l, "the tide") && width.String(l) > 100 {
			t.Errorf("row too wide: %q", l)
		}
	}
	x.leave()
}
