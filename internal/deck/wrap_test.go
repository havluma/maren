package deck

import (
	"strings"
	"testing"
)

// One long line that wraps over three rows (no Enter inside it) speaks with
// one Enter, the same as a short one: wrapping never matters.
func TestEnterSpeaksWrappedLine(t *testing.T) {
	x := newFixture(t, nil)
	x.waitFor("tell the harbor")
	x.typeIn(strings.TrimSpace(strings.Repeat("one long line without any line break in it ", 6)))
	x.waitFor("without any line break in it")
	x.send()
	x.waitFor("On it: one long line")
	x.leave()
}
