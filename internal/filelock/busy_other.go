//go:build !windows

package filelock

// busy reports whether the lock file was refused only for the moment;
// outside Windows an existing file is the only such case.
func busy(error) bool { return false }
