package cmd

import (
	"fmt"
	"os"
	"strings"
)

// inlineFiles are the commands that may go to a friend with a --file of
// this machine: its text goes along (inlineFile).
var inlineFiles = map[string]bool{"say": true, "answer": true, "brief": true, "wake": true, "claim": true}

// maxInline is how much --file text goes along to a friend in its command
// line (Windows keeps a command line under 32K characters).
const maxInline = 16 << 10

// inlineFile replaces --file <path> (a file of this machine) with its text
// as the command's last words, for a command that goes to a friend.
// --file - (standard input) goes along as it is.
func inlineFile(args []string) ([]string, error) {
	out := make([]string, 0, len(args))
	text := ""
	for i := 0; i < len(args); i++ {
		path, ok := "", false
		switch a := args[i]; {
		case a == "--file" && i+1 < len(args) && args[i+1] != "-":
			path, ok = args[i+1], true
			i++
		case strings.HasPrefix(a, "--file=") && a != "--file=-":
			path, ok = strings.TrimPrefix(a, "--file="), true
		}
		if !ok {
			out = append(out, args[i])
			continue
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", path, err)
		}
		text = strings.TrimSpace(strings.ReplaceAll(string(b), "\r\n", "\n"))
		if text == "" {
			return nil, fmt.Errorf("%s is empty", path)
		}
		if len(text) > maxInline {
			return nil, fmt.Errorf("%s is too long to send to a friend (%d KB, at most %d KB)", path, len(text)>>10, maxInline>>10)
		}
	}
	if text != "" {
		out = append(out, "--", text) // words, even when they start with -
	}
	return out, nil
}
