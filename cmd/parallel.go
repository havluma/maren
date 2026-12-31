package cmd

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
)

// printLog prints a log file without maren's header/footer comment lines;
// tail > 0 limits output to the last lines.
func printLog(path string, tail int) { printLogTo(os.Stdout, path, tail) }

// printLogTo writes a log (without maren's # lines), the last tail lines if > 0.
func printLogTo(w io.Writer, path string, tail int) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	var lines []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		if strings.HasPrefix(sc.Text(), "# ") {
			continue
		}
		lines = append(lines, sc.Text())
	}
	if tail > 0 && len(lines) > tail {
		lines = lines[len(lines)-tail:]
	}
	fmt.Fprintln(w, strings.TrimSpace(strings.Join(lines, "\n")))
}
