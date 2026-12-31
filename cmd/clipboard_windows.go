//go:build windows

package cmd

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"os/exec"
	"strings"
	"unicode/utf16"
)

// clipboardFiles saves a screenshot from the clipboard to png (and returns
// it), or returns the files copied in Explorer.
func clipboardFiles(png string) ([]string, error) {
	script := `Add-Type -AssemblyName System.Windows.Forms, System.Drawing
if ([Windows.Forms.Clipboard]::ContainsImage()) {
  [Windows.Forms.Clipboard]::GetImage().Save($env:MAREN_CLIP, [Drawing.Imaging.ImageFormat]::Png); "IMG"
} elseif ([Windows.Forms.Clipboard]::ContainsFileDropList()) {
  [Windows.Forms.Clipboard]::GetFileDropList() | ForEach-Object { "FILE $_" }
}`
	c := exec.Command("powershell.exe", "-NoProfile", "-STA", "-NonInteractive", "-Command", script)
	c.Env = append(os.Environ(), "MAREN_CLIP="+png)
	out, err := c.Output()
	if err != nil {
		return nil, err
	}
	return parseClipboard(string(out), png), nil
}

func parseClipboard(out, png string) []string {
	var files []string
	for _, l := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		switch {
		case l == "IMG":
			files = append(files, png)
		case strings.HasPrefix(l, "FILE "):
			files = append(files, strings.TrimPrefix(l, "FILE "))
		}
	}
	return files
}

// copyText puts text on the clipboard. clip.exe reads UTF-16 (it knows it
// by itself; a byte order mark would land on the clipboard too), so any
// text survives, not only the console's code page.
func copyText(text string) error {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\n", "\r\n")
	u := utf16.Encode([]rune(text))
	b := make([]byte, 2*len(u))
	for i, r := range u {
		binary.LittleEndian.PutUint16(b[2*i:], r)
	}
	ctx, cancel := context.WithTimeout(context.Background(), clipTimeout)
	defer cancel()
	c := exec.CommandContext(ctx, "clip.exe")
	c.Stdin = bytes.NewReader(b)
	return c.Run()
}
