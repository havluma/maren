package deck

import (
	"testing"

	"github.com/havluma/carrier/width"
)

// The deck's rows are measured with width.String: a glyph it counts narrower than Windows
// Terminal draws it makes a row wider on screen than the deck thinks (one way rows get cut).
// The widths are WT's: emoji-presentation glyphs (⚓ 🦦) two cells, the rest one.
func TestWidthCountsGlyphsAsWindowsTerminalDraws(t *testing.T) {
	for _, c := range []struct {
		s string
		w int
	}{
		{"⟲", 1}, {"✓", 1}, {"⚓", 2}, {"◌", 1}, {"∴", 1}, {"🦦", 2},
		{"─", 1}, {"│", 1}, {"╭", 1}, {"╮", 1}, {"╰", 1}, {"╯", 1}, {"▌", 1}, {"·", 1}, {"→", 1}, {"›", 1},
	} {
		if got := width.String(c.s); got != c.w {
			t.Errorf("width.String(%q) = %d, Windows Terminal draws %d", c.s, got, c.w)
		}
	}
}
