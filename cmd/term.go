package cmd

import (
	"os"
	"time"

	"golang.org/x/term"
)

// isTerminal reports whether maren talks to a terminal (both ways).
func isTerminal() bool {
	return term.IsTerminal(int(os.Stdout.Fd())) && term.IsTerminal(int(os.Stdin.Fd()))
}

// clipTimeout bounds a clipboard tool ('copy'): one that hangs must not
// keep a goroutine and a process forever.
const clipTimeout = 10 * time.Second
