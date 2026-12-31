//go:build !windows

package cmd

// hasConsoleWindow: only Windows loses the console window; elsewhere a
// console always has one.
func hasConsoleWindow() bool { return true }
