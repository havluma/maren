//go:build windows

package proc

import (
	"golang.org/x/sys/windows"
)

const processSuspendResume = 0x0800

var ntSuspend = windows.NewLazySystemDLL("ntdll.dll").NewProc("NtSuspendProcess")
