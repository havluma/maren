//go:build !windows

package cmd

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// clipboardFiles saves a screenshot from the clipboard to png.
func clipboardFiles(png string) ([]string, error) {
	var c *exec.Cmd
	switch {
	case runtime.GOOS == "darwin":
		c = exec.Command("osascript", "-e", `set f to (open for access POSIX file "`+png+`" with write permission)`,
			"-e", `write (the clipboard as «class PNGf») to f`, "-e", `close access f`)
	case os.Getenv("WAYLAND_DISPLAY") != "":
		c = exec.Command("sh", "-c", `wl-paste --type image/png > "$0"`, png)
	default:
		c = exec.Command("sh", "-c", `xclip -selection clipboard -t image/png -o > "$0"`, png)
	}
	if err := c.Run(); err != nil {
		return nil, errors.New("no image on the clipboard (or no clipboard tool)")
	}
	if st, err := os.Stat(png); err != nil || st.Size() == 0 {
		return nil, errors.New("no image on the clipboard")
	}
	return []string{png}, nil
}

// copyText puts text on the clipboard (pbcopy, wl-copy, xclip or xsel).
func copyText(text string) error {
	var tries [][]string
	switch {
	case runtime.GOOS == "darwin":
		tries = [][]string{{"pbcopy"}}
	case os.Getenv("WAYLAND_DISPLAY") != "":
		tries = [][]string{{"wl-copy"}, {"xclip", "-selection", "clipboard"}}
	default:
		tries = [][]string{{"xclip", "-selection", "clipboard"}, {"xsel", "--clipboard", "--input"}}
	}
	for _, t := range tries {
		if _, err := exec.LookPath(t[0]); err != nil {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), clipTimeout)
		defer cancel()
		c := exec.CommandContext(ctx, t[0], t[1:]...)
		c.Stdin = strings.NewReader(text)
		return c.Run()
	}
	return errors.New("no clipboard tool found (pbcopy, wl-copy, xclip or xsel)")
}

// clipboardHasFiles: elsewhere saving tells (clipboardFiles fails when
// there is no image).
func clipboardHasFiles() bool { return true }

// clipboardText returns the text on the clipboard ("" when it has none).
func clipboardText() (string, error) {
	var tries [][]string
	switch {
	case runtime.GOOS == "darwin":
		tries = [][]string{{"pbpaste"}}
	case os.Getenv("WAYLAND_DISPLAY") != "":
		tries = [][]string{{"wl-paste", "--no-newline", "--type", "text/plain"}, {"xclip", "-selection", "clipboard", "-o"}}
	default:
		tries = [][]string{{"xclip", "-selection", "clipboard", "-o"}, {"xsel", "--clipboard", "--output"}}
	}
	for _, t := range tries {
		if _, err := exec.LookPath(t[0]); err != nil {
			continue
		}
		out, err := exec.Command(t[0], t[1:]...).Output()
		if err != nil {
			return "", nil // no text (an image, or nothing)
		}
		return string(out), nil
	}
	return "", errors.New("no clipboard tool found (pbpaste, wl-paste, xclip or xsel)")
}
