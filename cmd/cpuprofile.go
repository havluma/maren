package cmd

import (
	"os"
	"runtime/pprof"
	"strconv"
	"time"
)

// profileIdle writes a CPU profile of this process when MAREN_CPUPROFILE
// names a file (#254): after MAREN_CPUPROFILE_AFTER seconds (default 60, so
// an idle console has settled) it profiles for MAREN_CPUPROFILE_SECS seconds
// (default 60). For measuring what wakes an idle console:
//
//	go tool pprof -top maren.exe idle.prof
//
// A console that ends before the span is over leaves an incomplete file.
// On Windows, time blocked in system calls (pipes, process waits) shows up
// in the profile too, so compare with the process's real CPU time.
func profileIdle() {
	path := os.Getenv("MAREN_CPUPROFILE")
	if path == "" {
		return
	}
	secs := func(k string, def int) time.Duration {
		if n, err := strconv.Atoi(os.Getenv(k)); err == nil && n >= 0 {
			return time.Duration(n) * time.Second
		}
		return time.Duration(def) * time.Second
	}
	after, span := secs("MAREN_CPUPROFILE_AFTER", 60), secs("MAREN_CPUPROFILE_SECS", 60)
	go func() {
		time.Sleep(after)
		f, err := os.Create(path)
		if err != nil {
			return
		}
		defer f.Close()
		if pprof.StartCPUProfile(f) != nil {
			return
		}
		time.Sleep(span)
		pprof.StopCPUProfile()
	}()
}
