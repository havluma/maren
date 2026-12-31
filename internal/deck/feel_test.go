package deck

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/havluma/carrier/term"
)

// A burst of sea news is one print: what came together is one write, not one each.
func TestSeaBurstIsOnePrint(t *testing.T) {
	var ch chan News
	x := newFixture(t, func(c *Config) { ch = pushes(c) })
	x.waitFor("tell the harbor")
	before := x.out.writes()
	go func() {
		for i := 0; i < 30; i++ {
			ch <- News{Event: &SeaEvent{At: time.Now(), Who: fmt.Sprint("Isle", i), What: "was merged"}}
		}
	}()
	x.waitFor("Isle29")
	time.Sleep(50 * time.Millisecond)
	if n := x.out.writes() - before; n > 20 {
		t.Errorf("30 events took %d writes", n)
	}
	x.leave()
}

// echoStats reads the key lines of a trace: the median and the largest echo.
func echoStats(t *testing.T, trace string) (med, max float64, n int) {
	b, _ := os.ReadFile(trace)
	var v []float64
	for _, l := range strings.Split(string(b), "\n") {
		i := strings.Index(l, "key   echo=")
		if i < 0 {
			continue
		}
		var e float64
		fmt.Sscanf(l[i+len("key   echo="):], "%fms", &e)
		v = append(v, e)
	}
	sort.Float64s(v)
	if len(v) == 0 {
		return 0, 0, 0
	}
	return v[len(v)/2], v[len(v)-1], len(v)
}

// Typing under load: news is pushed all the time (every 5 ms), and a tall
// stream is held. The echo of a key must stay a few ms.
func TestTypingEchoUnderLoad(t *testing.T) {
	trace := filepath.Join(t.TempDir(), "deck-trace.log")
	var ch chan News
	x := newFixtureH(t, 40, func(c *Config) { c.Trace = trace; ch = pushes(c) })
	x.waitFor("tell the harbor")
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		for {
			select {
			case ch <- News{Event: &SeaEvent{At: time.Now(), Who: "Isle", What: "was merged"}}:
			case <-stop:
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
	}()
	for i := 0; i < 150; i++ {
		x.typeIn("x")
		time.Sleep(7 * time.Millisecond)
	}
	x.leave()
	med, max, n := echoStats(t, trace)
	t.Logf("%d keys: echo median %.2f ms, max %.2f ms", n, med, max)
	if med > 5 {
		t.Errorf("echo median %.2f ms, want under 5", med)
	}
}

// What one key costs on the loop (box handle + draw into a buffer), measured
// over many keys: the clock of Windows ticks at 0.5 ms, so a single key shows 0.
func TestKeyCostIsMicroseconds(t *testing.T) {
	x := newFixtureH(t, 40, nil)
	x.waitFor("tell the harbor")
	x.leave()
	m := x.m
	m.done = false
	const n = 2000
	t0 := time.Now()
	for i := 0; i < n; i++ {
		m.onKey(term.Rune('x', 0))
	}
	per := time.Since(t0) / n
	t.Logf("a key costs %v on average (handle + draw)", per)
	if per > time.Millisecond {
		t.Errorf("a key costs %v, want under 1 ms", per)
	}
}

// The meter is always on: what is typed gives one summary line per period.
func TestMeterWritesSummary(t *testing.T) {
	file := filepath.Join(t.TempDir(), "logs", "deck-feel.log")
	x := newFixture(t, func(c *Config) {
		c.Meter = file
		c.MeterEvery = 20 * time.Millisecond
	})
	x.waitFor("tell the harbor")
	x.typeIn("abc")
	x.waitFor("⚓ › abc")
	var b []byte
	for i := 0; i < 200 && !strings.Contains(string(b), "keys="); i++ {
		time.Sleep(10 * time.Millisecond)
		b, _ = os.ReadFile(file)
	}
	x.leave()
	if !strings.Contains(string(b), "keys=") || !strings.Contains(string(b), "p95=") || !strings.Contains(string(b), "slowest=") {
		t.Errorf("no summary line: %q", b)
	}
	t.Log(string(b))
}

func TestMeterRotates(t *testing.T) {
	file := filepath.Join(t.TempDir(), "feel.log")
	_ = os.WriteFile(file, make([]byte, meterMax+1), 0o644)
	m := newMeter(file, 0)
	m.typed(time.Now(), time.Now(), time.Now())
	m.flush()
	if _, err := os.Stat(file + ".1"); err != nil {
		t.Errorf("not rotated: %v", err)
	}
	if fi, _ := os.Stat(file); fi == nil || fi.Size() > 300 {
		t.Errorf("new file should be one line")
	}
}
