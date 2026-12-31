package cmd

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

// textStdin is where --file - reads from (tests replace it).
var textStdin io.Reader = os.Stdin

// textFrom is a command's text: its words, then the file named by --file
// ("-": standard input), so long text with quotes and backticks needs no
// shell quoting. Either may be empty.
func textFrom(words []string, file string) (string, error) {
	text := strings.TrimSpace(strings.Join(words, " "))
	if file == "" {
		return text, nil
	}
	var b []byte
	var err error
	if file == "-" {
		b, err = io.ReadAll(textStdin)
	} else {
		b, err = os.ReadFile(file)
	}
	if err != nil {
		return "", fmt.Errorf("reading %s: %w", file, err)
	}
	in := strings.TrimSpace(strings.ReplaceAll(string(b), "\r\n", "\n"))
	if in == "" {
		if file == "-" {
			file = "standard input"
		}
		return "", fmt.Errorf("%s is empty", file)
	}
	if text == "" {
		return in, nil
	}
	return text + "\n\n" + in, nil
}

// fileFlag adds --file to a command that takes text.
func fileFlag(c *cobra.Command, to *string) {
	c.Flags().StringVar(to, "file", "", "read the text from this file (- reads standard input): no shell quoting needed")
}
