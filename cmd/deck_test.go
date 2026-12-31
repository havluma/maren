package cmd

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/havluma/carrier/msg"
	"github.com/havluma/vessel"

	"github.com/havluma/maren/internal/config"
	"github.com/havluma/maren/internal/deck"
)

// benchDeckHome is the home the deck benchmarks read: MAREN_BENCH_HOME (a real
// ~/.maren, to measure an idle console's looks), else the test's own.
func benchDeckHome(b *testing.B) {
	if h := os.Getenv("MAREN_BENCH_HOME"); h != "" {
		b.Setenv("MAREN_HOME", h)
	}
}

// What one beat of deckSea costs, look by look (MAREN_BENCH_HOME=~/.maren go test
// ./cmd -run XXX -bench DeckLook -benchtime 50x).
func BenchmarkDeckLook(b *testing.B) {
	benchDeckHome(b)
	files := map[string]string{}
	for _, v := range knownVessels() {
		if v.Name != "harbor" {
			files[v.Name] = v.Voice
		}
	}
	_, dir := harborPlace()
	b.Run("knownVessels", func(b *testing.B) {
		for range b.N {
			knownVessels()
		}
	})
	b.Run("repoVesselLive", func(b *testing.B) {
		for range b.N {
			repoVesselLive()
		}
	})
	b.Run("nextWake", func(b *testing.B) {
		for range b.N {
			nextWake()
		}
	})
	b.Run("deckReady", func(b *testing.B) {
		for range b.N {
			deckReady()
		}
	})
	b.Run("needs", func(b *testing.B) {
		n := &deck.NeedsFile{Path: filepath.Join(dir, "needs.md")}
		for range b.N {
			n.Read()
		}
	})
	b.Run("doingTail", func(b *testing.B) {
		d := newDoingTail(filepath.Join(dir, "doing.log"))
		for range b.N {
			d.next()
		}
	})
	b.Run("readSea", func(b *testing.B) { // every beat: each vessel's voice file
		cur := vessel.Cursor{}
		for n, f := range files {
			_, _ = vessel.ReadSea(map[string]string{n: f}, cur, true)
		}
		b.ResetTimer()
		for range b.N {
			for n, f := range files {
				_, _ = vessel.ReadSea(map[string]string{n: f}, cur, false)
			}
		}
	})
}

// The console reads the sea itself: a vessel there at the start is heard from its end, one met
// later from its first line, each line as the vessel (no server).
func TestDeckSeaReadsTheVoicesInProcess(t *testing.T) {
	home := t.TempDir()
	t.Setenv("MAREN_HOME", home)
	t.Setenv("OWEN_HOME", home)
	say := func(dir, text string) {
		f, err := os.OpenFile(filepath.Join(dir, "voice.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		f.WriteString(msg.FormatVoice(time.Now(), msg.Message{Kind: msg.Tell, From: "wick", To: "harbor", Text: text}) + "\n")
	}
	wick, late := t.TempDir(), t.TempDir()
	say(wick, "before")
	if err := config.SetInTable("vessels", "wick", filepath.ToSlash(wick)); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var got []string
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	go deckSea(ctx, "", func(n deck.News) {
		if n.Voice != nil {
			mu.Lock()
			got = append(got, n.Voice.Vessel+":"+n.Voice.Line.Text)
			mu.Unlock()
		}
	})
	time.Sleep(500 * time.Millisecond) // the first look
	say(wick, "after")
	say(late, "first")
	if err := config.SetInTable("vessels", "late", filepath.ToSlash(late)); err != nil {
		t.Fatal(err)
	}
	for range 100 {
		mu.Lock()
		n := len(got)
		mu.Unlock()
		if n >= 2 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	time.Sleep(500 * time.Millisecond) // nothing twice
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 2 || !(got[0] == "wick:after" && got[1] == "late:first" || got[0] == "late:first" && got[1] == "wick:after") {
		t.Fatalf("heard %q, want wick:after and late:first once each", got)
	}
}
