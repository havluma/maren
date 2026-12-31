package cmd

import (
	"fmt"
	"os"

	"github.com/havluma/maren/internal/name"
)

// info tells the user something on stderr. Its fixed text is said in the
// current name ("owen list x" reads "maren list x"); the values are not.
func info(format string, a ...any) { fmt.Fprintf(os.Stderr, sayFormat(format)+"\n", a...) }

// errorf is fmt.Errorf with its fixed text said in the current name, like info.
func errorf(format string, a ...any) error { return fmt.Errorf(name.SayFormat(format), a...) }

// say and sayFormat give a fixed text or a printf format the current name
// (see name.Say); they are here because many functions have a local name.
func say(text string) string         { return name.Say(text) }
func sayFormat(format string) string { return name.SayFormat(format) }

// exists: something is at path p.
func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
