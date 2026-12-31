package cmd

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/havluma/carrier/msg"
	"github.com/havluma/maren/internal/config"
	"github.com/havluma/maren/internal/hosts"
)

// The captain's window speaks to the harbor through three vessel commands only: vessel append (his
// words to its inbox; their id), vessel up (it lives) and vessel follow (its voice, each line
// with its id, from a position). Where the harbor lives is one setting (harborPlace): here they
// run as they are, on a friend through ssh, the friend's own way (hosts.Host.Script).

// harborVessel is `vessel <args...>` for the harbor at place ("" the harbor; placeOf): here, or
// on its friend over ssh by its full path (a friend's ssh commands may not have it on PATH).
func harborVessel(ctx context.Context, place string, args ...string) (*exec.Cmd, error) {
	friend, _ := placeOf(place)
	if friend == "" {
		bin := vesselBin()
		if bin == "" {
			return nil, errors.New("vessel is not installed")
		}
		return exec.CommandContext(ctx, bin, args...), nil
	}
	hs, err := hosts.Load()
	if err != nil {
		return nil, err
	}
	h := hs[friend]
	if h == nil {
		return nil, fmt.Errorf("the harbor is on %s, which is not a friend (maren friend)", friend)
	}
	parts := []string{"$HOME/.local/bin/vessel"}
	for _, a := range args {
		parts = append(parts, hosts.Quote(a))
	}
	c, err := h.Script(strings.Join(parts, " "), false)
	if err != nil {
		return nil, err
	}
	return exec.CommandContext(ctx, c.Path, c.Args[1:]...), nil
}

// harborUp starts the harbor when its run/live.lock is dead: vessel up <harbor> (it looks
// itself). Here it lives as maren's vessels do (liveEnv, never in its folder).
func harborUp() error {
	c, err := harborVessel(context.Background(), "", "up", harborDir())
	if err != nil {
		return err
	}
	if friend, _ := harborPlace(); friend == "" {
		c.Dir, c.Env = config.Home(), liveEnv(harborDir())
	}
	if out, err := c.CombinedOutput(); err != nil {
		return errors.New(lastOr(string(out), err.Error()))
	}
	return nil
}

// harborLast is how many of the harbor's last messages a console that starts shows.
const harborLast = 40

// harborAppend gives the captain's words to the harbor: vessel append <harbor> words --file -.
func harborAppend(text string) (string, error) {
	id, err := appendAt(context.Background(), "", text)
	if err != nil {
		return "", err
	}
	if err := harborUp(); err != nil {
		return id, fmt.Errorf("your words wait in its inbox, but it did not start: %w", err)
	}
	return id, nil
}

// appendAt is vessel append <dir> words --file - (the captain's words on stdin) at place; their id.
func appendAt(ctx context.Context, place, text string) (string, error) {
	_, dir := placeOf(place)
	c, err := harborVessel(ctx, place, "append", dir, "words", "--file", "-")
	if err != nil {
		return "", err
	}
	c.Stdin = strings.NewReader(text)
	out, err := c.CombinedOutput()
	id := strings.TrimSpace(string(out))
	if err != nil {
		return "", errors.New(lastOr(id, err.Error()))
	}
	if _, perr := strconv.ParseInt(id, 10, 64); perr != nil {
		return "", errors.New("vessel append said no id: " + lastOr(id, ""))
	}
	return id, nil
}

// harborFollow runs vessel follow (the harbor at place) from after (an id; "" its last
// messages) and gives each line to on with its id until ctx ends or the follow ends; the last
// id it gave, and true when its friend could not be reached (ssh's 255, nothing came).
func harborFollow(ctx context.Context, place, after string, on func(id string, v msg.Voice)) (string, bool) {
	fctx, cancel := context.WithCancel(ctx)
	defer cancel()
	friend, dir := placeOf(place)
	c, err := harborVessel(fctx, place, harborFollowArgs(dir, after)...)
	if err != nil {
		return after, false
	}
	out, err := c.StdoutPipe()
	if err != nil || c.Start() != nil {
		return after, false
	}
	before := after
	after = readFollow(out, after, on)
	cancel() // a follow whose output stopped being read is ended, never waited for while it writes
	_ = c.Wait()
	return after, friend != "" && after == before && c.ProcessState.ExitCode() == 255
}

// harborFollowArgs: a start (after "", a fresh console or one after a tide, whose deck skips them)
// shows the last messages; a follow that broke goes on after the last id it gave, no doubles.
func harborFollowArgs(dir, after string) []string {
	if after != "" {
		return []string{"follow", dir, "--after", after}
	}
	return []string{"follow", dir, "--last", strconv.Itoa(harborLast)}
}

// readFollow gives each "<id> <voice line>" of r to on until r ends; the last id it gave.
// A line has no length limit (a bufio.Scanner stopped at its buffer's end, and the console
// heard nothing more of the harbor).
func readFollow(r io.Reader, after string, on func(id string, v msg.Voice)) string {
	br := bufio.NewReader(r)
	for {
		b, err := br.ReadString('\n')
		id, line, ok := strings.Cut(strings.TrimRight(b, "\r\n"), " ")
		if v, vok := msg.ParseVoice(line); ok && vok {
			after = id
			on(id, v)
		}
		if err != nil {
			return after
		}
	}
}

// followHarbor follows the harbor's voice until ctx ends: a follow that ends (a tide, ssh gone)
// is begun again a second later after the last id it gave.
func followHarbor(ctx context.Context, after string, on func(id string, v msg.Voice)) {
	followPlace(ctx, "", after, on, func(bool) {})
}

// followPlace follows the harbor at place as followHarbor does; down hears after each follow
// whether its friend could not be reached (it is tried again 30s later).
func followPlace(ctx context.Context, place, after string, on func(id string, v msg.Voice), down func(bool)) {
	for ctx.Err() == nil {
		var out bool
		after, out = harborFollow(ctx, place, after, on)
		wait := time.Second
		if down(out); out {
			wait = 30 * time.Second
		}
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
	}
}

// placeOf is where the harbor at place is: "" the harbor (harborPlace), else "<friend>:<path>".
func placeOf(place string) (friend, dir string) {
	if place == "" {
		return harborPlace()
	}
	return splitHarbor(place)
}

// harborsAlso are the harbors of the setting harbors_also ("vant:/home/user/.maren/harbor-vant").
func harborsAlso() []string {
	if g, err := config.LoadGlobal(); err == nil {
		return g.HarborsAlso
	}
	return nil
}

// alsoName is the name a harbor shows in the console: harbor, or harbor·<friend>.
func alsoName(place string) string {
	f, _ := placeOf(place)
	return strings.TrimSuffix("harbor·"+f, "·")
}

// harborVoices prints the last lines of each harbor's voice, under its name: the follows read
// for 10 seconds, nothing is written ('maren harbor --voices').
func harborVoices() error {
	for _, place := range append([]string{""}, harborsAlso()...) {
		ctx, stop := context.WithTimeout(context.Background(), 10*time.Second)
		if _, out := harborFollow(ctx, place, "", func(id string, v msg.Voice) { fmt.Println(alsoName(place), id, v.String()) }); out {
			fmt.Println(alsoName(place) + ": not reachable")
		}
		stop()
	}
	return nil
}

func lastOr(s, or string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return or
	}
	ls := strings.Split(s, "\n")
	return strings.TrimSpace(ls[len(ls)-1])
}
