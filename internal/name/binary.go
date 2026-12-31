package name

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"time"
)

// ExeName is base as a program file name on this system (base.exe on Windows).
func ExeName(base string) string {
	if runtime.GOOS == "windows" {
		return base + ".exe"
	}
	return base
}

// Aside is a free name to move p aside to: p.old-<time>, with -2, -3, ...
// when that is taken (two moves in one second must not replace each other).
func Aside(p string) string {
	base := p + ".old-" + time.Now().Format("20060102-150405")
	a := base
	for i := 2; ; i++ {
		if _, err := os.Lstat(a); errors.Is(err, os.ErrNotExist) {
			return a
		}
		a = fmt.Sprintf("%s-%d", base, i)
	}
}
