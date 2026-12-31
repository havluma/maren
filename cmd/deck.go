package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/havluma/carrier/msg"
	"github.com/havluma/vessel"

	"github.com/havluma/maren/internal/caller"
	"github.com/havluma/maren/internal/config"
	"github.com/havluma/maren/internal/deck"
)

// runDeck runs the console: the harbor's talk and an input box. It lets a
// new maren (the tide) come in at a quiet moment and then starts again as
// it, through the keeper (see restartAsNew).
func runDeck() error {
	takeKeeper()  // a keeper started this console (a tide before): nothing it starts may take it for its own
	profileIdle() // MAREN_CPUPROFILE: what an idle console does (#254)
	deckLog(fmt.Sprintf("console started (pid %d, maren %s)", os.Getpid(), version))
	if friend, dir := harborPlace(); friend == "" { // the vessels that lived when the machine stopped take what waits
		if _, err := startVesselProcess("revive", "", "revive", dir); err != nil {
			deckLog("vessel revive: " + err.Error())
		}
	}
	g, _ := config.LoadGlobal()
	light := g != nil && g.Theme == "light" // no terminal query
	person := ""
	if g != nil {
		person = g.Person
	}
	m := deck.New(deck.Config{
		HarborPerson: harborPerson(), // the harbor's [vessel] person: its act-on lines

		Person:    person,
		Append:    deckAppend,
		OnOar:     deckOnOar,
		Light:     light,
		TideReady: deckReady, // a prepared tide, or a maren another process swapped in
		ApplyTide: deckApplyTide,
		Busy:      deckTideBusy, // no swap without a console window, nor while another console lands
		Log:       deckLog,
		Notice:    deckTideNotice(),
		HandFile:  deckHandFile(),
		Follow:    deckFollow,
		Last:      harborLast, // of all the harbors together, placed by time
		Trace:     deckTraceFile(),
		Meter:     filepath.Join(config.Home(), "logs", "deck-feel.log"),
		ReflowLog: filepath.Join(config.Home(), "logs", "deck-reflow.log"),

		Names:        deckNames,
		Copy:         copyText,
		Paste:        deckPaste,
		DraftsFile:   deckDraftsFile(),
		OldDraftFile: deckOldDraftFile(),
		ViewFile:     filepath.Join(config.Home(), "deck-view"),
		HarborWaits:  harborWaitsSince, // a wait for an answer ends when the harbor is done
	})
	err := m.Run()
	m.Flush() // what is in the box now stays (a tide swap, closing)
	if err == nil && m.Restart() {
		return restartAsNew()
	}
	return err
}

// deckFollow follows what the console shows and pushes each line as it is written: the
// harbor's voice by vessel follow (always from its
// last messages, after a tide too: the deck draws none from before its start then, the stream
// before is still on the screen), and the sea itself, in process (deckSea): its state and the
// voice of each other vessel.
func deckFollow(ctx context.Context, push func(deck.News)) {
	name := harborCollective(harborDir())
	go followHarbor(ctx, "", func(id string, v msg.Voice) {
		push(deck.News{Voice: &deck.Voice{Vessel: "harbor", Name: name, ID: id, Line: v}})
	})
	for _, place := range harborsAlso() {
		name, was := alsoName(place), false
		go followPlace(ctx, place, "", func(id string, v msg.Voice) { push(deck.News{Voice: alsoVoice(name, id, v)}) }, func(out bool) {
			if out && !was {
				push(deck.News{Note: name + ": not reachable"})
			}
			was = out
		})
	}
	go deckSea(ctx, name, push)
}

// deckSea reads the sea in process: every 200ms the new lines of the vessels' voice files
// (the harbor's is followed by vessel follow), and each second the vessels known, what runs
// and what waits (pushed when it changed). The vessels there at the start are read from their end,
// one met later from its first line.
func deckSea(ctx context.Context, name string, push func(deck.News)) {
	cur, fresh := vessel.Cursor{}, true
	var files map[string]string
	var islands []deck.LiveItem // what ran at the last look
	var was string
	var doing *doingTail      // what the harbor runs, line by line (a harbor here)
	var needs *deck.NeedsFile // what needs the captain: the harbor's needs.md (a harbor here), read again when it changed
	if friend, dir := harborPlace(); friend == "" {
		doing = newDoingTail(filepath.Join(dir, "doing.log"))
		needs = &deck.NeedsFile{Path: filepath.Join(dir, "needs.md")}
	}
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for beat := 0; ; beat++ {
		if beat%5 == 0 {
			files = map[string]string{}
			for _, v := range knownVessels() {
				if v.Name != "harbor" {
					files[v.Name] = v.Voice
				}
			}
			s, now, runs := deck.Sea{}, time.Now(), repoVesselLive() // a repo vessel's turn, its chatter live
			still := map[string]bool{}
			for _, r := range runs {
				still[r.Key] = true
			}
			for _, r := range islands { // an island that no longer works folds: one line, once
				if !still[r.Key] {
					r.Done, r.OK, r.Took, r.Result = true, true, now.Sub(r.Since), "its turn ended"
					if step := oneLineText(r.Step); step != "" {
						r.Result = "its turn ended; last: " + step
					}
					s.Live = append(s.Live, r)
				}
			}
			islands = runs
			s.Live = append(s.Live, runs...)
			s.Tide, s.Ready = nextWake(), deckReady()
			if needs != nil {
				s.Needs = needs.Read()
			}
			if b, _ := json.Marshal(s); string(b) != was {
				was = string(b)
				push(deck.News{State: &s})
			}
		}
		for n, f := range files {
			vs, _ := vessel.ReadSea(map[string]string{n: f}, cur, fresh)
			for _, v := range vs {
				if strings.EqualFold(v.To, "harbor") && name != "" { // the laptop's harbor: harbor·laptop
					v.To = name
				}
				push(deck.News{Voice: &deck.Voice{Vessel: n, Line: v}})
			}
		}
		fresh = false
		if doing != nil {
			for _, c := range doing.next() {
				push(deck.News{Doing: c})
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// deckHandFile is where a tide hands over the harbors' last line ids to the console after, in
// this terminal (its keeper's pid: the keeper starts it, or it is the keeper).
func deckHandFile() string {
	k := keptBy
	if k == "" {
		k = strconv.Itoa(os.Getpid())
	}
	return filepath.Join(config.Home(), "deck-hand-"+k)
}

// deckOnOar says whether the harbor runs on the oar's own loop (its
// spinner is then the swell): it always does.
func deckOnOar() bool { return true }

// deckTraceFile is where the console writes its timing trace (what a key
// costs, what else its loop does) when MAREN_DECK_TRACE is set; else "".
func deckTraceFile() string {
	if os.Getenv("MAREN_DECK_TRACE") == "" {
		return ""
	}
	return filepath.Join(config.Home(), "deck-trace.log")
}

// deckAppend gives the captain's words to the harbor (its id is the one waited for) and, without
// waiting, to each harbor of harbors_also: one that cannot be reached never holds the harbor.
func deckAppend(text string) (string, error) {
	for _, place := range harborsAlso() {
		go func() {
			ctx, stop := context.WithTimeout(context.Background(), time.Minute)
			defer stop()
			if _, err := appendAt(ctx, place, text); err != nil {
				deckLog(alsoName(place) + " did not get " + caller.PersonRef(harborPerson()) + "'s words: " + err.Error())
			}
		}()
	}
	return harborAppend(text)
}

// harborCollective is the harbor's name in the collective ([collective] as of its vessel.toml:
// harbor·laptop); "" when it says none.
func harborCollective(dir string) string {
	var m struct {
		Collective struct{ As string } `toml:"collective"`
	}
	toml.DecodeFile(filepath.Join(dir, "vessel.toml"), &m)
	return m.Collective.As
}

// alsoVoice is a line of a harbor of harbors_also as the console shows it: under its name
// (harbor·vant), its ids (and the re: ids of its answers) its own, never the harbor's.
func alsoVoice(name, id string, v msg.Voice) *deck.Voice {
	if strings.EqualFold(v.From, "harbor") {
		v.From = name
	}
	if i := strings.Index(v.About, "re: "); i >= 0 {
		v.About = v.About[:i+4] + name + "/" + strings.ReplaceAll(strings.ReplaceAll(v.About[i+4:], " ", ""), ",", ","+name+"/")
	}
	return &deck.Voice{Vessel: name, ID: name + "/" + id, Line: v}
}
