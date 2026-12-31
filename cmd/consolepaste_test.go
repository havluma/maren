package cmd

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/havluma/maren/internal/config"
)

// Pasted screenshots go to the harbor's attachments, named by the minute,
// never over an earlier one (#57).
func TestPasteFile(t *testing.T) {
	t.Setenv("MAREN_HOME", t.TempDir())
	if d := pasteDir(); filepath.Base(d) != "attachments" {
		t.Fatalf("without a harbor: %s", d)
	}
	h := filepath.Join(config.VesselsDir(), "harbor")
	if err := os.MkdirAll(h, 0o755); err != nil {
		t.Fatal(err)
	}
	dir := pasteDir()
	if dir != filepath.Join(h, "attachments") {
		t.Fatalf("pasteDir = %s", dir)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 11, 4, 14, 4, 30, 0, time.Local)
	p, err := pasteFile(dir, at)
	if err != nil || filepath.Base(p) != "paste-2026-11-04-1404.png" {
		t.Fatalf("name %s %v", p, err)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("the name was not reserved: %v", err)
	}
	if p2, _ := pasteFile(dir, at); filepath.Base(p2) != "paste-2026-11-04-1404-2.png" {
		t.Fatalf("second name %s", p2)
	}
	// pastes at the same moment never share a file
	var mu sync.Mutex
	seen := map[string]bool{}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p, err := pasteFile(dir, at)
			mu.Lock()
			defer mu.Unlock()
			if err != nil || seen[p] {
				t.Errorf("pasteFile = %s %v (taken twice: %v)", p, err, seen[p])
			}
			seen[p] = true
		}()
	}
	wg.Wait()
}

// The real clipboard: text in, text out (changes the clipboard, so only
// when asked: MAREN_CLIPBOARD_TEST=1; what was on it is put back).
func TestClipboardTextRoundTrip(t *testing.T) {
	if os.Getenv("MAREN_CLIPBOARD_TEST") == "" {
		t.Skip("set MAREN_CLIPBOARD_TEST=1 to use the real clipboard")
	}
	before, _ := clipboardText()
	defer func() {
		if before != "" {
			_ = copyText(before)
		}
	}()
	want := "line one åäö\nline two ✓"
	if err := copyText(want); err != nil {
		t.Fatal(err)
	}
	got, err := clipboardText()
	if err != nil {
		t.Fatal(err)
	}
	if got != "line one åäö\r\nline two ✓" && got != want {
		t.Fatalf("clipboard %q", got)
	}
	p, err := consolePaste(false)
	if err != nil || p.Text != got {
		t.Fatalf("consolePaste = %+v %v", p, err)
	}
	// only an image counts: text is not one
	if _, err := consolePaste(true); !errors.Is(err, errNothingToPaste) {
		t.Fatalf("image-only paste of text: %v", err)
	}
}

// A screenshot on the real clipboard is saved and its path given
// (Windows; MAREN_CLIPBOARD_TEST=1, what was on it is put back as text).
func TestClipboardImageRoundTrip(t *testing.T) {
	if os.Getenv("MAREN_CLIPBOARD_TEST") == "" || runtime.GOOS != "windows" {
		t.Skip("set MAREN_CLIPBOARD_TEST=1 on Windows to use the real clipboard")
	}
	t.Setenv("MAREN_HOME", t.TempDir())
	before, _ := clipboardText()
	defer func() {
		if before != "" {
			_ = copyText(before)
		}
	}()
	script := `Add-Type -AssemblyName System.Windows.Forms, System.Drawing
$b = New-Object Drawing.Bitmap 4, 4
[Windows.Forms.Clipboard]::SetImage($b)`
	if out, err := exec.Command("powershell.exe", "-NoProfile", "-STA", "-NonInteractive", "-Command", script).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	for _, imageOnly := range []bool{true, false} {
		p, err := consolePaste(imageOnly)
		if err != nil || !p.Image || len(p.Files) != 1 || p.Text != "" {
			t.Fatalf("consolePaste(%v) = %+v %v", imageOnly, p, err)
		}
		if st, err := os.Stat(p.Files[0]); err != nil || st.Size() == 0 || !strings.HasPrefix(filepath.Base(p.Files[0]), "paste-") {
			t.Fatalf("screenshot file %s: %v", p.Files[0], err)
		}
	}
}
