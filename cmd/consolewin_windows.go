//go:build windows

package cmd

import "golang.org/x/sys/windows"

var getConsoleWindow = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetConsoleWindow")

// hasConsoleWindow is whether this process still has a console window. An
// orphan console whose terminal was closed has none (GetConsoleWindow is 0).
func hasConsoleWindow() bool {
	if getConsoleWindow.Find() != nil {
		return true // cannot tell: count it as having one
	}
	h, _, _ := getConsoleWindow.Call()
	return h != 0
}
