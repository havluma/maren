package cmd

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/havluma/maren/internal/config"
	"github.com/havluma/maren/internal/deck"
)

// A vessel thinks (docs/SEA.md): a message for it (maren say <vessel>, a
// wake, the news that a child of its ended) waits in its inbox (maren's
// state, <home>/vessels/<name>/run) until its live process takes it and
// runs its turn (vessel live; the harbor's turns run here), one at a time
// per vessel. It decides itself.

// repoVesselLimit is the most one turn of a repo vessel may take.
const repoVesselLimit = 15 * time.Minute

// The harbor's run folder (live.lock, inbox) is beside its listening, never in its folder,
// which is a git repo that travels.
func repoVesselRunDir(n string) string {
	if n == roleHarbor && harborLiveVessel() { // the vessel's own: in its folder (run/ git-ignored)
		return filepath.Join(harborDir(), "run")
	}
	if n == roleHarbor { // the old harbor's, beside its folder
		return filepath.Join(config.Home(), "listen", "run")
	}
	return filepath.Join(vesselHome(n), "run")
}

// harborLiveVessel: the harbor lives as `vessel live <harbor folder>` (harbor_live_vessel).
func harborLiveVessel() bool {
	g, err := config.LoadGlobal()
	return err == nil && g.HarborLiveVessel != nil && *g.HarborLiveVessel
}

func repoVesselInbox(n string) string { return filepath.Join(repoVesselRunDir(n), "inbox") }

// repoVesselTurnLog is the log of the vessel's latest turn: the message on
// its first line, then the turn as the oar shows it (its words, a line per
// tool call); the console's stream shows it live (repoVesselLive).
func repoVesselTurnLog(n string) string { return filepath.Join(repoVesselRunDir(n), "turn.log") }

// readHead is the first n bytes of the file from, cut back to a whole
// line (none when the file is not there).
func readHead(from string, n int64) ([]byte, error) {
	if n <= 0 {
		return nil, nil
	}
	f, err := os.Open(from)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	head := make([]byte, n)
	k, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return nil, err
	}
	head = head[:k]
	if i := bytes.LastIndexByte(head, '\n'); i >= 0 {
		return head[:i+1], nil
	}
	return nil, nil
}

// repoVesselLive is the repo vessels whose turns run now, as the console's
// stream shows them: a live block under the vessel's name with the message
// it thinks over and its latest step (its words or a tool call). It looks
// only at files (the turn lock, the end of the turn's log).
func repoVesselLive() []deck.LiveItem {
	ents, _ := os.ReadDir(vesselsDir())
	var out []deck.LiveItem
	for _, e := range ents {
		n := e.Name()
		lock := filepath.Join(repoVesselRunDir(n), "turn.lock")
		b, err := os.ReadFile(lock)
		if err != nil {
			continue
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
		if err != nil || !lockOwnerAlive(lock, pid) {
			continue
		}
		it := deck.LiveItem{Key: "vessel:" + n, Vessel: true, Name: n, What: "thinks over a message"}
		if st, err := os.Stat(lock); err == nil {
			it.Since = st.ModTime()
		}
		log := repoVesselTurnLog(n)
		if st, err := os.Stat(log); err == nil && !st.ModTime().Before(it.Since) {
			if head, err := readHead(log, 64<<10); err == nil {
				first, _, _ := strings.Cut(string(head), "\n")
				if m := oneLineText(first); m != "" { // whole: the console wraps it
					it.What = "thinks over: " + m
				}
			}
		}
		out = append(out, it)
	}
	return out
}

// queueRepoVesselTurn puts a message in the vessel's inbox; the vessel's own
// process takes it (started now when it does not live yet).
func queueRepoVesselTurn(n, text string) error {
	if _, err := inboxAdd(n, text); err != nil {
		return err
	}
	if livePid(n) > 0 {
		return nil
	}
	_, err := startLive(n)
	return err
}

// inboxAdd puts a message in the vessel's inbox: its file, gone once a turn took it.
func inboxAdd(n, text string) (string, error) {
	if err := os.MkdirAll(repoVesselInbox(n), 0o755); err != nil {
		return "", err
	}
	f := filepath.Join(repoVesselInbox(n), fmt.Sprintf("%020d.md", time.Now().UnixNano()))
	if err := os.WriteFile(f+".tmp", []byte(text), 0o644); err != nil {
		return "", err
	}
	return f, os.Rename(f+".tmp", f)
}

// inboxNext is the oldest message waiting for n ("" none).
func inboxNext(n string) string {
	ents, _ := os.ReadDir(repoVesselInbox(n)) // sorted by name: oldest first
	for _, e := range ents {
		if strings.HasSuffix(e.Name(), ".md") {
			return filepath.Join(repoVesselInbox(n), e.Name())
		}
	}
	return ""
}

// inboxTake takes every message waiting for n as one text, oldest first
// ("" none): what came in during a turn makes one turn, not one each.
func inboxTake(n string) string {
	var texts []string
	for f := inboxNext(n); f != ""; f = inboxNext(n) {
		if b, err := os.ReadFile(f); err == nil {
			texts = append(texts, strings.TrimSpace(string(b)))
		}
		_ = os.Remove(f)
	}
	return strings.Join(texts, "\n\n")
}

// holdRepoVessel takes the vessel's one-turn lock; ok false when a living
// process holds it.
func holdRepoVessel(n string) (release func(), ok bool) {
	lock := filepath.Join(repoVesselRunDir(n), "turn.lock")
	_ = os.MkdirAll(repoVesselRunDir(n), 0o755)
	for range 2 {
		f, err := os.OpenFile(lock, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			fmt.Fprint(f, os.Getpid())
			f.Close()
			return func() { _ = os.Remove(lock) }, true
		}
		b, _ := os.ReadFile(lock)
		if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && pid != os.Getpid() && lockOwnerAlive(lock, pid) {
			return nil, false
		}
		_ = os.Remove(lock) // its holder is gone
	}
	return nil, false
}

// newsHead begins a message to the harbor that is not the captain's (news, a rest, the catch-up):
// its answer is its own chatter, not an answer to him.
const newsHead = "news: "
