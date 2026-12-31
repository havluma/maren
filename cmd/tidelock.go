package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/havluma/maren/internal/proc"
)

// What is left of the tide's self-landing (the deps update moved out of maren):
// the event log and the landing lock (a friend catch-up and the cache trim take
// it).

func tideEventsFile() string { return filepath.Join(tideDir(), "events.log") }

// tideEvent adds a line to the tide's event log (kind: landed, failed, ...).
func tideEvent(kind, text string) {
	_ = os.MkdirAll(tideDir(), 0o755)
	f, err := os.OpenFile(tideEventsFile(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s\t%s\t%s\n", time.Now().Format(time.RFC3339), kind, oneLineText(text))
}

type tideEv struct {
	At   time.Time
	Kind string // landed, failed, conflict, error
	Text string
}

// tideEvents are the events since t, oldest first.
func tideEvents(since time.Time) []tideEv {
	f, err := os.Open(tideEventsFile())
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []tideEv
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		parts := strings.SplitN(sc.Text(), "\t", 3)
		if len(parts) != 3 {
			continue
		}
		at, err := time.Parse(time.RFC3339, parts[0])
		if err != nil || at.Before(since) {
			continue
		}
		out = append(out, tideEv{At: at, Kind: parts[1], Text: parts[2]})
	}
	return out
}

func landingLock() string { return filepath.Join(tideDir(), "landing.pid") }

// lockLanding makes sure only one landing runs; release with the func. A
// lock left by a landing that died is taken over.
func lockLanding() (func(), error) {
	_ = os.MkdirAll(tideDir(), 0o755)
	for try := 0; try < 2; try++ {
		f, err := os.OpenFile(landingLock(), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			_, _ = f.WriteString(strconv.Itoa(os.Getpid()))
			f.Close()
			return func() { _ = os.Remove(landingLock()) }, nil
		}
		b, rerr := os.ReadFile(landingLock())
		if rerr != nil {
			return nil, err
		}
		if pid, _ := strconv.Atoi(strings.TrimSpace(string(b))); pid > 0 && proc.Alive(pid) {
			return nil, fmt.Errorf("a landing runs already (pid %d)", pid)
		}
		_ = os.Remove(landingLock()) // left by a landing that died
	}
	return nil, errors.New("could not take the landing lock " + landingLock())
}

// landingByOther is the pid of another live process that holds the landing
// lock (0 when none).
func landingByOther() int {
	b, err := os.ReadFile(landingLock())
	if err != nil {
		return 0
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	if pid <= 0 || pid == os.Getpid() || !proc.Alive(pid) {
		return 0
	}
	return pid
}

// lastLinesOf is the last n lines of s.
func lastLinesOf(s string, n int) string {
	l := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(l) > n {
		l = l[len(l)-n:]
	}
	return strings.Join(l, "\n")
}
