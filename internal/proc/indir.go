package proc

import (
	"path/filepath"
	"runtime"
	"strings"
)

// InDir returns the pids of running processes named one of names whose
// program file is inside dir (this process is never in the list). A program
// moved aside while it runs (maren.exe.old-..., by a tide) counts too.
func InDir(dir string, names ...string) ([]int, error) {
	all := append([]string{}, names...)
	for _, n := range names {
		all = append(all, n+".*")
	}
	pids, err := Named(all...)
	var out []int
	for _, pid := range pids {
		if exe := Exe(pid); exe != "" && Inside(exe, dir) {
			out = append(out, pid)
		}
	}
	return out, err
}

// Inside says whether p is dir or inside it (any case on Windows).
func Inside(p, dir string) bool {
	p, dir = filepath.Clean(p), filepath.Clean(dir)
	if len(p) < len(dir) {
		return false
	}
	head := p[:len(dir)]
	same := head == dir
	if runtime.GOOS == "windows" {
		same = strings.EqualFold(head, dir)
	}
	return same && (len(p) == len(dir) || p[len(dir)] == '\\' || p[len(dir)] == '/' || strings.HasSuffix(dir, string(filepath.Separator)))
}
