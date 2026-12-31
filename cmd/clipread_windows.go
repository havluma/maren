//go:build windows

package cmd

import (
	"errors"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Reading the clipboard straight from Windows: quick (no PowerShell), so
// a text paste with Ctrl+V feels like typing.

var (
	user32                         = windows.NewLazySystemDLL("user32.dll")
	procOpenClipboard              = user32.NewProc("OpenClipboard")
	procCloseClipboard             = user32.NewProc("CloseClipboard")
	procGetClipboardData           = user32.NewProc("GetClipboardData")
	procIsClipboardFormatAvailable = user32.NewProc("IsClipboardFormatAvailable")
	kernel32clip                   = windows.NewLazySystemDLL("kernel32.dll")
	procGlobalLock                 = kernel32clip.NewProc("GlobalLock")
	procGlobalUnlock               = kernel32clip.NewProc("GlobalUnlock")
	procGlobalSize                 = kernel32clip.NewProc("GlobalSize")
)

const (
	cfBitmap      = 2
	cfDIB         = 8
	cfUnicodeText = 13
	cfHDrop       = 15
	cfDIBV5       = 17
)

func clipFormat(f uintptr) bool {
	r, _, _ := procIsClipboardFormatAvailable.Call(f)
	return r != 0
}

// clipboardHasFiles reports whether the clipboard holds a picture or
// copied files (worth starting PowerShell to save them).
func clipboardHasFiles() bool {
	return clipFormat(cfDIB) || clipFormat(cfDIBV5) || clipFormat(cfBitmap) || clipFormat(cfHDrop)
}

// clipboardText returns the text on the clipboard ("" when it has none).
func clipboardText() (string, error) {
	if !clipFormat(cfUnicodeText) {
		return "", nil
	}
	runtime.LockOSThread() // open and close on one thread
	defer runtime.UnlockOSThread()
	opened := false
	for i := 0; i < 10; i++ { // another program may hold it a moment
		if r, _, _ := procOpenClipboard.Call(0); r != 0 {
			opened = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !opened {
		return "", errors.New("the clipboard is busy (another program holds it)")
	}
	defer procCloseClipboard.Call()
	h, _, _ := procGetClipboardData.Call(cfUnicodeText)
	if h == 0 {
		return "", nil
	}
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		return "", errors.New("could not read the clipboard")
	}
	defer procGlobalUnlock.Call(h)
	size, _, _ := procGlobalSize.Call(h)
	n := int(size / 2)
	// p is memory GlobalLock pinned (not Go's): read it in place
	u := unsafe.Slice((*uint16)(*(*unsafe.Pointer)(unsafe.Pointer(&p))), n)
	for i, c := range u {
		if c == 0 {
			u = u[:i]
			break
		}
	}
	return windows.UTF16ToString(u), nil
}
