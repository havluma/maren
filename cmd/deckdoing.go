package cmd

import (
	"bytes"
	"os"
	"strconv"
	"strings"
	"time"
)

// doingTail reads the new lines of a doing.log (the harbor's: <RFC3339 time> tab command, one
// per bash call a turn runs; a command with lines comes strconv.Quote'd and is unquoted here): only what is written after it was made, whole lines only. A file
// cut shorter (the vessel keeps its tail) is read from its start again, the lines before the last
// one seen left out.
type doingTail struct {
	path string
	off  int64
	seen time.Time
}

func newDoingTail(path string) *doingTail {
	t := &doingTail{path: path, seen: time.Now().Truncate(time.Second)}
	if fi, err := os.Stat(path); err == nil {
		t.off = fi.Size()
	}
	return t
}

// next is the commands written since the last call.
func (t *doingTail) next() (cmds []string) {
	fi, err := os.Stat(t.path)
	if err != nil || fi.Size() == t.off {
		return nil
	}
	if fi.Size() < t.off {
		t.off = 0
	}
	b, err := os.ReadFile(t.path)
	if err != nil || int64(len(b)) < t.off {
		return nil
	}
	b = b[t.off:]
	if i := bytes.LastIndexByte(b, '\n'); i >= 0 {
		b = b[:i+1]
	} else {
		return nil
	}
	t.off += int64(len(b))
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		at, cmd, ok := strings.Cut(l, "\t")
		if ts, err := time.Parse(time.RFC3339, at); ok && err == nil {
			if ts.Before(t.seen) {
				continue
			}
			t.seen = ts
		}
		if cmd = strings.TrimSpace(cmd); ok && cmd != "" {
			if strings.HasPrefix(cmd, `"`) {
				if u, err := strconv.Unquote(cmd); err == nil {
					cmd = u
				}
			}
			cmds = append(cmds, cmd)
		}
	}
	return cmds
}
