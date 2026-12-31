package agent

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// HistoryFile finds the newest .jsonl file in agentDir whose name contains id.
func HistoryFile(agentDir, id string) string { return historyFile(agentDir, id) }

// historyFile finds the newest .jsonl file under agentDir whose name holds
// id. Walking a long-used harbor's folder (thousands of files) costs about
// 140 ms on Windows, and the console asks every few seconds (#257), so what
// a walk found is kept: the matching files, and the time of the agent folder
// and of each folder holding a match. Until one of those folders changes (a
// file added, removed or renamed in it), a kept file is gone or histFull has
// passed, only those are looked at again.
func historyFile(agentDir, id string) string {
	k := histKey{agentDir, id}
	histMu.Lock()
	e, ok := histCache[k]
	histMu.Unlock()
	if ok && e.unchanged() {
		if best, ok := e.newest(); ok {
			return best
		}
	}
	e = walkHistory(agentDir, id)
	histMu.Lock()
	if e.dirs == nil {
		delete(histCache, k)
	} else {
		histCache[k] = e
	}
	histMu.Unlock()
	best, _ := e.newest()
	return best // a file gone since the walk: not the newest any more
}

type histKey struct{ dir, id string }

type histEntry struct {
	dirs  map[string]time.Time // every folder walked, with its time then (nil: not kept)
	files []string             // the matching files
	at    time.Time            // when it was walked
}

var (
	histMu    sync.Mutex
	histCache = map[histKey]histEntry{}
	histWalks int // how often a folder was walked (tests)
)

// histTrust: a folder changed this shortly before the walk may change again
// within the same tick of its clock, unseen; it is walked again.
const histTrust = 2 * time.Second

// histFull: the whole folder is walked again at least this often.
var histFull = 5 * time.Minute

func walkHistory(agentDir, id string) histEntry {
	histMu.Lock()
	histWalks++
	histMu.Unlock()
	e := histEntry{dirs: map[string]time.Time{}, at: time.Now()}
	_ = filepath.WalkDir(agentDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == agentDir {
				e.dirs = nil // no folder (yet): nothing to keep
			}
			return nil
		}
		if d.IsDir() {
			if info, err := d.Info(); err == nil && e.dirs != nil {
				e.dirs[p] = info.ModTime()
			}
			return nil
		}
		if strings.HasSuffix(d.Name(), ".jsonl") && strings.Contains(d.Name(), id) {
			e.files = append(e.files, p)
		}
		return nil
	})
	if e.dirs == nil {
		return e
	}
	// Looking at every folder again costs too (a harbor has hundreds): only
	// the agent folder and those that held a match are looked at; a new
	// conversation elsewhere is found by the next full walk (histFull).
	keep := map[string]time.Time{}
	for _, d := range append([]string{agentDir}, dirsOf(e.files)...) {
		if t, ok := e.dirs[d]; ok {
			keep[d] = t
		}
	}
	e.dirs = keep
	return e
}

func dirsOf(files []string) []string {
	var out []string
	for _, f := range files {
		out = append(out, filepath.Dir(f))
	}
	return out
}

// unchanged reports whether none of the kept folders changed since the
// walk, and the walk is younger than histFull.
func (e histEntry) unchanged() bool {
	if e.dirs == nil || time.Since(e.at) >= histFull {
		return false
	}
	for d, was := range e.dirs {
		info, err := os.Stat(d)
		if err != nil || !info.ModTime().Equal(was) || e.at.Sub(was) < histTrust {
			return false
		}
	}
	return true
}

// newest is the newest of the files (ok false: one is gone, walk again).
func (e histEntry) newest() (string, bool) {
	ok := true
	var best string
	var bestTime time.Time
	for _, f := range e.files {
		info, err := os.Stat(f)
		if err != nil {
			ok = false
			continue
		}
		if info.ModTime().After(bestTime) {
			best, bestTime = f, info.ModTime()
		}
	}
	return best, ok
}
