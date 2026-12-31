package git

import (
	"context"
	"testing"
)

// A stopped git's children must not hold its output open for ever (#203).
func TestCommandHasWaitDelay(t *testing.T) {
	if c := Command(context.Background(), "version"); c.WaitDelay <= 0 {
		t.Fatalf("WaitDelay is %v, want a bound", c.WaitDelay)
	}
}
