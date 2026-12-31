package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/havluma/maren/internal/config"
)

// pasted is what the clipboard had for a paste: text, or files (a
// screenshot is saved as one first).
type pasted struct {
	Text  string
	Files []string
	Image bool // Files[0] is a screenshot saved from the clipboard
}

// errNothingToPaste: the clipboard has no text, image or files.
var errNothingToPaste = errors.New("the clipboard has no text, screenshot or files")

// Ctrl+V in the console (#57): the text on the clipboard, or a screenshot
// saved as a file whose path goes into the message.

// consolePaste reads the clipboard for a paste in the console or the
// editor. imageOnly: the terminal pasted the text itself (or found none).
func consolePaste(imageOnly bool) (pasted, error) {
	if !imageOnly {
		text, err := clipboardText()
		if err != nil {
			return pasted{}, err
		}
		if text != "" {
			return pasted{Text: text}, nil
		}
	}
	if !clipboardHasFiles() {
		return pasted{}, errNothingToPaste
	}
	dir := pasteDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return pasted{}, err
	}
	png, err := pasteFile(dir, time.Now())
	if err != nil {
		return pasted{}, err
	}
	files, err := clipboardFiles(png)
	image := len(files) > 0 && files[0] == png
	if !image {
		os.Remove(png) // reserved, not used (copied files, or nothing)
	}
	switch {
	case err != nil:
		return pasted{}, fmt.Errorf("could not take the screenshot from the clipboard: %w", err)
	case len(files) == 0:
		return pasted{}, errNothingToPaste
	}
	return pasted{Files: files, Image: image}, nil
}

// pasteDir is where pasted screenshots are kept: the harbor's attachments
// (the harbor reads them; a message names them by path), or maren's home.
func pasteDir() string {
	if d := filepath.Join(config.VesselsDir(), "harbor"); exists(d) {
		return filepath.Join(d, "attachments")
	}
	return filepath.Join(config.Home(), "attachments")
}

// pasteFile reserves the file for a screenshot pasted at t (it creates it,
// empty): paste-2026-11-04-1404.png, or with -2, -3 when that one is taken,
// also by a paste running at the same moment.
func pasteFile(dir string, t time.Time) (string, error) {
	base := "paste-" + t.Format("2006-01-02-1504")
	for i := 1; i < 1000; i++ {
		p := filepath.Join(dir, base+".png")
		if i > 1 {
			p = filepath.Join(dir, fmt.Sprintf("%s-%d.png", base, i))
		}
		f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			f.Close()
			return p, nil
		}
		if !os.IsExist(err) {
			return "", err
		}
	}
	return "", fmt.Errorf("too many screenshots pasted in %s this minute", dir)
}
