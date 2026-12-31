package deck

import (
	"slices"
	"strings"
	"time"

	"github.com/havluma/carrier/stream"
)

// The stream is what was said, as ordinary scrolling output above the input
// box: one block for each time someone speaks, with a thin coloured bar at
// its left (one colour for each kind of speaker, the same every time), the
// speaker's name and the time, dim, on its first line, and a blank line
// between blocks. Nothing is cut: a long line goes on to the next row. How it
// looks is the carrier's (its stream package: pure, quick to test); this
// file says who speaks, and deck.go prints the rows.

type (
	speaker  = stream.Speaker
	part     = stream.Part
	renderer = stream.Renderer
)

const (
	spPerson   = stream.Person     // the captain's words (and what he adds to a running turn)
	spHarbor   = stream.Agent      // the harbor's answer, with its tool calls
	spSea      = stream.System     // events from the sea: news, a tide, a failure
	spIsland   = stream.System + 1 // an island speaking
	spDeckhand = stream.Helper     // a deckhand
	spVessel   = stream.Peer       // another vessel
)

// The console's own names and colours for the speakers (256-colour codes,
// for a dark terminal and a light one).
func init() {
	stream.Palette = map[speaker]stream.Look{
		spPerson:   {Label: "you", Dark: 110, Light: 25},       // soft blue
		spHarbor:   {Label: "harbor", Dark: 80, Light: 30},     // sea green-teal
		spIsland:   {Label: "island", Dark: 114, Light: 28},    // leaf green
		spDeckhand: {Label: "deckhand", Dark: 179, Light: 130}, // sand, amber
		spVessel:   {Label: "vessel", Dark: 176, Light: 91},    // heather, violet
		spSea:      {Label: "sea", Dark: 245, Light: 243},      // grey
	}
}

// chunk is what was put in the stream, as something that makes its rows for
// a width: the text is kept, not the rows, so every row can be wrapped again
// when the terminal gets another width.
type chunk func(r renderer) []string

// block is a chunk of one new block (see stream.Renderer.Block).
func block(who string, sp speaker, name string, at, now time.Time, parts ...part) chunk {
	return func(r renderer) []string {
		if !slices.ContainsFunc(parts, func(p part) bool { return strings.Contains(p.Text, "-|") }) && sp != spSea {
			return r.Block(sp, name, at, now, parts...)
		}
		head := r.Head(sp, name, stream.Stamp(at, now)) // a table in it, or the sea's own words: drawn here
		if sp == spSea {
			head = styles(r.Width()+1, r.Light).head(grey, "sea", who, stream.Stamp(at, now), "news")
		}
		rows := []string{"", head}
		for _, p := range parts {
			rows = append(rows, bodyRows(r, sp, p)...)
		}
		return rows
	}
}
