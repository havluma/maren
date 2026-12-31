package deck

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/havluma/carrier/msg"
	"github.com/havluma/vessel"
)

// personFrameBase is the frame the console drew at base (75d159b9, before the rename) for
// person "Erik": copied from its %q print.
const personFrameBase = "\n\x1b[1;38;5;110merik\x1b[0m  \x1b[2m09:42\x1b[0m\n\x1b[38;5;110m▌\x1b[0m \x1b[1mis the PR green?\x1b[0m\n\n\x1b[38;5;80mharbor\x1b[0m\x1b[2m → \x1b[0m\x1b[38;5;110mErik\x1b[0m  \x1b[2m09:42  ~ draft\x1b[0m\n\x1b[2;38;5;245mlooking at CI\x1b[0m\n\n\x1b[1;38;5;80mharbor\x1b[0m  \x1b[2m09:42\x1b[0m\n\x1b[38;5;80m▌\x1b[0m \x1b[1mYes, green.\x1b[0m\n\n\x1b[38;5;208m▌\x1b[0m \x1b[1;38;5;208m⌛ act\x1b[0m  \x1b[38;5;216mbackend\x1b[0m\x1b[2m → \x1b[0m\x1b[38;5;80mharbor\x1b[0m  \x1b[2m09:42  tell\x1b[0m\n\x1b[38;5;208m▌\x1b[0m PR #281 is green; ⌛ Erik to merge it.\n\n\x1b[38;5;208m▌\x1b[0m \x1b[1;38;5;208m⌛ act\x1b[0m  \x1b[38;5;216mbackend\x1b[0m\x1b[2m → \x1b[0m\x1b[38;5;80mharbor\x1b[0m  \x1b[2m09:42  tell\x1b[0m\n\x1b[38;5;208m▌\x1b[0m ⌛Erik merge too\n\n\x1b[48;5;94m\x1b[38;5;208m▌\x1b[0m\x1b[48;5;94m \x1b[1;38;5;208m?\x1b[0m\x1b[48;5;94m \x1b[38;5;208mbackend → erik\x1b[0m\x1b[48;5;94m  \x1b[38;5;252m09:42  question · ask\x1b[0m\x1b[48;5;94m                                                           \x1b[0m\n\x1b[38;5;208m▌\x1b[0m merge now?"

// A harbor whose person is "Erik" (config.toml person and [vessel] person) draws the very frame
// the console drew before the rename: the same heads, the same ⌛ act-on, the same question.
func TestPersonErikFrameAsBase(t *testing.T) {
	t.Cleanup(func() { actPerson = vessel.DefaultPerson })
	at := time.Date(2026, 12, 31, 9, 42, 0, 0, time.Local)
	var buf bytes.Buffer
	m := New(Config{Person: "Erik", HarborPerson: "Erik"})
	m.now = func() time.Time { return at.Add(time.Minute) }
	m.attach(&buf, 100)
	m.started = at.Add(-time.Hour)
	for _, x := range []struct {
		vessel string
		mm     msg.Message
	}{
		{"harbor", msg.Message{Kind: msg.Tell, From: "erik", To: "harbor", Text: "is the PR green?"}},
		{"harbor", msg.Message{Kind: msg.Words, From: "harbor", About: "turn · re: 7", Text: "looking at CI\n"}},
		{"harbor", msg.Message{Kind: msg.Tell, From: "harbor", To: "erik", About: "re: 7", Text: "Yes, green."}},
		{"backend", msg.Message{Kind: msg.Tell, From: "backend", To: "harbor", Text: "PR #281 is green; ⌛ Erik to merge it."}},
		{"backend", msg.Message{Kind: msg.Tell, From: "backend", To: "harbor", Text: "⌛Erik merge too"}},
		{"backend", msg.Message{Kind: msg.Ask, From: "backend", To: "erik", Text: "merge now?"}},
	} {
		m.onNews([]News{{Voice: &Voice{Vessel: x.vessel, Line: msg.Voice{Time: at, Message: x.mm}}}})
	}
	if got := m.restream(); got != personFrameBase {
		t.Errorf("frame differs from base:\n got %q\nwant %q", got, personFrameBase)
	}
}

// The default harbor person is the captain: "⌛ captain" is act-on, a bare "⌛ Erik" is not.
func TestDefaultPersonActOn(t *testing.T) {
	t.Cleanup(func() { actPerson = vessel.DefaultPerson })
	New(Config{})
	if !actOn("PR is green; ⌛ captain to merge") || !actOn("⌛captain merge") {
		t.Error("⌛ captain is not act-on for the default harbor")
	}
	if actOn("PR is green; ⌛ Erik to merge") {
		t.Error("⌛ Erik is act-on for a captain harbor")
	}
}

// The name in the heads comes from Config.Person (config.toml person=): "you" when unset. The
// F2 view that keeps only the chat is "only chat" whatever the name.
func TestPersonNameInHeads(t *testing.T) {
	at := time.Now()
	words := Voice{Vessel: "harbor", Line: msg.Voice{Time: at, Message: msg.Message{Kind: msg.Tell, From: "captain", To: "harbor", Text: "one"}}}
	answer := Voice{Vessel: "harbor", Line: msg.Voice{Time: at, Message: msg.Message{Kind: msg.Done, From: "harbor", To: "captain", Text: "two"}}}
	for _, c := range []struct{ person, want, not string }{{"", "you", "Ada"}, {"Ada", "Ada", "you"}} {
		m := New(Config{Person: c.person})
		for i, x := range []Voice{words, answer} {
			head := strings.ToLower(strip(strings.Join(m.voiceChunk(x, at)(renderer{W: 100}), "\n"))) // his own head in lowercase
			want := strings.ToLower(c.want)
			if i == 1 { // the answer's head is bare, as his words': "harbor  HH:MM"
				want = "harbor  "
			}
			if !strings.Contains(head, want) || strings.Contains(head, strings.ToLower(c.not)) {
				t.Errorf("person %q: block %q, want %q and not %q", c.person, head, want, c.not)
			}
		}
		rows := strip(strings.Join(liveEvent(renderer{W: 100}, m.person(), SeaEvent{Who: "sea", What: "x", At: at}, at), "\n"))
		if !strings.Contains(rows, "→ "+c.want) {
			t.Errorf("person %q: news %q, want it to %q", c.person, rows, c.want)
		}
		if got := views[len(views)-1].name; got != "only chat" {
			t.Errorf("person %q: the last view is %q, want %q", c.person, got, "only chat")
		}
		for i := range views {
			if strings.Contains(views[i].name, "Ada") || strings.Contains(views[i].name, "you") {
				t.Errorf("view %q names a person", views[i].name)
			}
		}
	}
}

// A view kept by an older console under its old name still comes back.
func TestViewFileOldName(t *testing.T) {
	file := filepath.Join(t.TempDir(), "view")
	if err := os.WriteFile(file, []byte("only Erik\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if m := New(Config{ViewFile: file}); views[m.view].name != "only chat" {
		t.Errorf("view %q, want %q", views[m.view].name, "only chat")
	}
}
