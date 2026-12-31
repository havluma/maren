//go:build windows

package filelock

import (
	"errors"
	"syscall"
)

// errSharingViolation is ERROR_SHARING_VIOLATION, which syscall does not name.
const errSharingViolation syscall.Errno = 32

// busy reports whether Windows refused the lock file only because another
// process holds it or is still removing it (a sharing violation, or access
// denied while the file is pending delete); that is worth another try.
func busy(err error) bool {
	return errors.Is(err, syscall.ERROR_ACCESS_DENIED) ||
		errors.Is(err, errSharingViolation)
}
