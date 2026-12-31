package deck

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/havluma/carrier/term"
)

// The meter is always on and costs a few clock reads per key: for every key
// it keeps, in memory, the time from the moment the reader took the key to
// the moment the region's write came back (echo), split in three stages:
// wait (read -> loop took it), handle (the box) and write (the terminal's
// Write). Once a minute one summary line goes to Config.Meter (count, p50,
// p95, max of echo, and the stage with the largest p95); the file is rotated
// when it gets over meterMax. The line also says how many bytes were passed
// to the terminal's Write: per key (bytes/key p50, p95, max) and in all since
// the last line (out, keys or not, so paint while idle shows too). Nothing is
// written while no key was typed and nothing was written to the terminal.

const (
	meterMax   = 32 << 10 // bytes; over this the file becomes <file>.1
	meterEvery = time.Minute
)

type keySample struct {
	echo, wait, handle, write time.Duration
	bytes                     int64
}

type meter struct {
	file  string
	every time.Duration

	mu      sync.Mutex
	arrived []time.Time
	samples []keySample

	wrote      atomic.Int64 // ns spent in the terminal's Write since last taken
	wroteBytes atomic.Int64 // bytes passed to the terminal's Write since last taken (per key)
	outBytes   atomic.Int64 // bytes passed to the terminal's Write since the last flush
}

func newMeter(file string, every time.Duration) *meter {
	if file == "" {
		return nil
	}
	if every <= 0 {
		every = meterEvery
	}
	return &meter{file: file, every: every}
}

// stamp passes the events on and notes when each was read.
func (t *meter) stamp(in <-chan term.Event, stop <-chan struct{}) <-chan term.Event {
	out := make(chan term.Event, 256)
	go func() {
		for {
			select {
			case e, ok := <-in:
				if !ok {
					return
				}
				if e.Type == term.KeyEvent {
					t.mu.Lock()
					t.arrived = append(t.arrived, time.Now())
					t.mu.Unlock()
				}
				select {
				case out <- e:
				case <-stop:
					return
				}
			case <-stop:
				return
			}
		}
	}()
	return out
}

func (t *meter) arrival() time.Time {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.arrived) == 0 {
		return time.Time{}
	}
	a := t.arrived[0]
	t.arrived = t.arrived[1:]
	return a
}

// typed notes a key that was read at arrived, taken by the loop at start and drawn at end.
func (t *meter) typed(arrived, start, end time.Time) {
	if arrived.IsZero() {
		arrived = start
	}
	w := time.Duration(t.wrote.Swap(0))
	s := keySample{echo: end.Sub(arrived), wait: start.Sub(arrived), write: w, bytes: t.wroteBytes.Swap(0)}
	s.handle = max(end.Sub(start)-w, 0)
	t.mu.Lock()
	t.samples = append(t.samples, s)
	t.mu.Unlock()
}

// timedWriter is the terminal as the region sees it; it counts the time its Write takes.
type timedWriter struct {
	w io.Writer
	m *meter
}

func (w timedWriter) Write(p []byte) (int, error) {
	t0 := time.Now()
	n, err := w.w.Write(p)
	w.m.wrote.Add(int64(time.Since(t0)))
	w.m.wroteBytes.Add(int64(n))
	w.m.outBytes.Add(int64(n))
	return n, err
}

// run writes a summary line every minute until stop is closed (and a last one then).
func (t *meter) run(stop <-chan struct{}) {
	tick := time.NewTicker(t.every)
	defer tick.Stop()
	for {
		select {
		case <-tick.C:
			t.flush()
		case <-stop:
			t.flush()
			return
		}
	}
}

func pct(d []time.Duration, p float64) time.Duration {
	if len(d) == 0 {
		return 0
	}
	return d[min(int(p*float64(len(d)-1)+0.5), len(d)-1)]
}

// summary makes the line for samples ("" when there are none).
func summary(at time.Time, ss []keySample, out int64) string {
	if len(ss) == 0 {
		if out == 0 {
			return ""
		}
		return fmt.Sprintf("%s keys=0 out=%d", at.Format("2006-01-02 15:04:05"), out)
	}
	col := func(f func(keySample) time.Duration) []time.Duration {
		d := make([]time.Duration, len(ss))
		for i, s := range ss {
			d[i] = f(s)
		}
		sort.Slice(d, func(i, j int) bool { return d[i] < d[j] })
		return d
	}
	echo := col(func(s keySample) time.Duration { return s.echo })
	stages := []struct {
		name string
		d    []time.Duration
	}{
		{"wait", col(func(s keySample) time.Duration { return s.wait })},
		{"handle", col(func(s keySample) time.Duration { return s.handle })},
		{"write", col(func(s keySample) time.Duration { return s.write })},
	}
	slow := stages[0]
	for _, s := range stages[1:] {
		if pct(s.d, .95) > pct(slow.d, .95) {
			slow = s
		}
	}
	by := col(func(s keySample) time.Duration { return time.Duration(s.bytes) })
	return fmt.Sprintf("%s keys=%d echo p50=%s p95=%s max=%s slowest=%s p95=%s max=%s bytes/key p50=%d p95=%d max=%d out=%d",
		at.Format("2006-01-02 15:04:05"), len(ss), ms(pct(echo, .5)), ms(pct(echo, .95)), ms(echo[len(echo)-1]),
		slow.name, ms(pct(slow.d, .95)), ms(slow.d[len(slow.d)-1]), pct(by, .5), pct(by, .95), by[len(by)-1], out)
}

func (t *meter) flush() {
	t.mu.Lock()
	ss := t.samples
	t.samples = nil
	t.mu.Unlock()
	line := summary(time.Now(), ss, t.outBytes.Swap(0))
	if line == "" {
		return
	}
	appendLine(t.file, line)
}

// appendLine adds one line to file (made with its folder; rotated over meterMax).
func appendLine(file, line string) {
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return
	}
	if fi, err := os.Stat(file); err == nil && fi.Size() > meterMax {
		_ = os.Remove(file + ".1")
		_ = os.Rename(file, file+".1")
	}
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintln(f, line)
}

// logReflow adds one line to Config.ReflowLog (always on; "" = none): a full
// redraw (F2, F3), or a resize event (which redraws only the footer).
func (m *Model) logReflow(format string, a ...any) {
	if m.cfg.ReflowLog != "" {
		appendLine(m.cfg.ReflowLog, time.Now().Format("2006-01-02 15:04:05.000")+" "+fmt.Sprintf(format, a...))
	}
}

// redraw is the one full redraw: the screen and the scrollback are wiped and
// the stream is printed again; cause says what asked for it. The size the
// screen had at the last redraw is the old size.
func (m *Model) redraw(cause string) {
	t0 := time.Now()
	s := m.restream()
	rows := strings.Count(s, "\n") + 1
	w := lastRows(s, maxWrite)
	blank := ""
	if m.h > 1 { // the stream ends at the window's bottom however short: blank rows over it
		blank = strings.Repeat("\n", m.h-1)
	}
	m.region.Reset(blank + w)
	if m.oldW == 0 { // no resize since the start
		m.oldW, m.oldH = m.w, m.h
	}
	m.logReflow("reflow cause=%s old=%dx%d new=%dx%d rows=%d wrote=%d ms=%s", cause, m.oldW, m.oldH, m.w, m.h, rows, strings.Count(w, "\n")+1, ms(time.Since(t0)))
	m.oldW, m.oldH = m.w, m.h
}

// maxWrite is how many rows a full redraw writes to the terminal: the pane keeps them
// all (in-app scroll), but the terminal chews ~1 ms a row (18652 rows froze it 15 s,
// 2 Dec), so its own scrollback only gets the last ones.
const maxWrite = 2000

// lastRows is the last n rows of s.
func lastRows(s string, n int) string {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == '\n' {
			if n--; n == 0 {
				return s[i+1:]
			}
		}
	}
	return s
}
