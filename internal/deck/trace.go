package deck

import (
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/havluma/carrier/term"
)

// The trace (MAREN_DECK_TRACE=1, written to deck-trace.log in maren's home)
// measures what a key costs: from the moment the deck's reader takes it to
// the moment the box is drawn (echo=), how long it waited for the loop
// (wait=) and what the loop was busy with just before (behind=). Everything
// else the loop does that takes 1 ms or more is a line too, by kind: turn
// (the harbor's text), spin, save, names, tide, probe (the slow look came
// back; its own reads are "read" lines, off the loop), draw. A deck without
// the trace has no tracer and pays nothing.

type tracer struct {
	mu      sync.Mutex
	f       *os.File
	arrived []time.Time // when the keys that are on their way to the loop were read

	// the loop's own (only the loop touches these)
	lastKind string
	lastEnd  time.Time
	lastDur  time.Duration
}

// traceSlow is what the loop does that is worth a line.
const traceSlow = time.Millisecond

func newTracer(file string) *tracer {
	if file == "" {
		return nil
	}
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return nil
	}
	t := &tracer{f: f}
	t.line("trace on (pid %d)", os.Getpid())
	return t
}

func (t *tracer) line(format string, a ...any) {
	t.mu.Lock()
	defer t.mu.Unlock()
	fmt.Fprintf(t.f, "%s  %s\n", time.Now().Format("15:04:05.000"), fmt.Sprintf(format, a...))
}

func ms(d time.Duration) string { return fmt.Sprintf("%.2fms", float64(d)/float64(time.Millisecond)) }

// stamp passes the events on and notes when each was read.
func (t *tracer) stamp(in <-chan term.Event, stop <-chan struct{}) <-chan term.Event {
	out := make(chan term.Event, 256)
	go func() {
		for {
			select {
			case e, ok := <-in:
				if !ok {
					return
				}
				t.mu.Lock()
				t.arrived = append(t.arrived, time.Now())
				t.mu.Unlock()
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

func (t *tracer) arrival() time.Time {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.arrived) == 0 {
		return time.Time{}
	}
	a := t.arrived[0]
	t.arrived = t.arrived[1:]
	return a
}

// work notes a piece of the loop's work that took from start to end.
func (t *tracer) work(kind string, start, end time.Time) {
	d := end.Sub(start)
	if d >= traceSlow { // only what could hold a key is "behind"
		t.lastKind, t.lastEnd, t.lastDur = kind, end, d
		t.line("loop  %-8s %s", kind, ms(d))
	}
}

// typed notes a key that was handled (drawn at end), taken by the loop at start.
func (t *tracer) typed(arrived, start, end time.Time) {
	if arrived.IsZero() {
		arrived = start
	}
	behind := ""
	if t.lastKind != "" && t.lastEnd.After(arrived) {
		behind = fmt.Sprintf(" behind=%s(%s)", t.lastKind, ms(t.lastDur))
	}
	t.line("key   echo=%s wait=%s%s", ms(end.Sub(arrived)), ms(start.Sub(arrived)), behind)
}

// read notes a read of the slow look that runs off the loop.
func (t *tracer) read(what string, d time.Duration) {
	if d >= traceSlow {
		t.line("read  %-8s %s (off the loop)", what, ms(d))
	}
}

// timed runs f and notes how long the loop was busy with it.
func (m *Model) timed(kind string, f func()) {
	if m.trace == nil {
		f()
		return
	}
	t0 := time.Now()
	f()
	m.trace.work(kind, t0, time.Now())
}

func (t *tracer) close() {
	t.mu.Lock()
	defer t.mu.Unlock()
	_ = t.f.Close()
}
