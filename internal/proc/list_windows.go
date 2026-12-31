//go:build windows

package proc

import (
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Named returns the pids of running processes whose program is one of
// names (without .exe, any case), except this process.
func Named(names ...string) ([]int, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snap)
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	var out []int
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		exe := strings.TrimSuffix(strings.ToLower(windows.UTF16ToString(e.ExeFile[:])), ".exe")
		if int(e.ProcessID) != selfPID && matchName(exe, names) {
			out = append(out, int(e.ProcessID))
		}
	}
	return out, nil
}
