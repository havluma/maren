package cmd

import (
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/havluma/maren/internal/config"
)

// The Go build cache grows and grows. Once a day, when no tide builds and no
// chore runs, the tide watch looks at its size and empties it when it is over
// cacheLimit. Never while something builds: a clean cache under a running
// build broke a build on 19 Nov.

const (
	cacheLimit = 3 << 30 // bytes
	cacheEvery = 24 * time.Hour
)

func cacheTrimFile() string { return filepath.Join(tideDir(), "cache-trim.last") }
func cacheTrimLog() string  { return filepath.Join(tideDir(), "cache-trim.log") }

// cacheTrimWhy says why the cache may not be looked at now ("" when it may):
// it was looked at within a day, or a tide builds, or a chore runs.
func cacheTrimWhy(last, now time.Time, tideBuilds bool, chores int) string {
	switch {
	case now.Sub(last) < cacheEvery:
		return "looked at lately"
	case tideBuilds:
		return "a tide builds"
	case chores > 0:
		return "a chore runs"
	}
	return ""
}

// tideBuilding: a landing holds its lock, or the next maren is being built.
func tideBuilding() bool {
	if _, err := os.Stat(landingLock()); err == nil {
		return true
	}
	_, err := os.Stat(tideNext() + ".tmp")
	return err == nil
}

// runningChores is 0: maren no longer runs chores (the vessel's chore act does).
func runningChores() int { return 0 }

func dirSize(dir string) int64 {
	var n int64
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if fi, e := d.Info(); e == nil {
				n += fi.Size()
			}
		}
		return nil
	})
	return n
}

func cacheTrimNote(format string, a ...any) {
	_ = os.MkdirAll(tideDir(), 0o755)
	if f, err := os.OpenFile(cacheTrimLog(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
		fmt.Fprintf(f, "%s %s\n", time.Now().Format(time.RFC3339), fmt.Sprintf(format, a...))
		f.Close()
	}
}

// Once a day the tide watch also trims maren's own files (C: was 99% full on
// 25 Nov): archived runs older than archiveKeep, and the folders of ended
// deckhands (kind deckhand, no run/live.lock, nothing changed for
// deckhandKeep). Never a keeper, a keeper's child (a name with a dot), the
// harbor or a name in tide_never_trim, or a folder with a run/live.lock; a keeper's repos/ and trees/ are
// inside the keeper, so never either.
const (
	archiveKeep  = 24 * time.Hour
	deckhandKeep = time.Hour // old kinds (no vessel.toml): archiveKeep
)

// trimNever is the vessel names never trimmed: the harbor and the setting
// tide_never_trim (config.Global.NeverTrim). A config that cannot be read
// gives an error, and then nothing is trimmed.
func trimNever() (map[string]bool, error) {
	g, err := config.LoadGlobal()
	if err != nil {
		return nil, err
	}
	return g.NeverTrim(), nil
}

// trimMarenFiles removes the old archived runs and the ended deckhands' folders
// under home (~/.maren); it returns what it removed (archive/<name>,
// vessels/<name>) and the bytes freed.
func trimMarenFiles(home string, now time.Time) (removed []string, freed int64) {
	never, err := trimNever()
	if err != nil {
		cacheTrimNote("nothing trimmed: %v", err)
		return nil, 0
	}
	drop := func(p, name string) {
		n := dirSize(p)
		if err := removeTree(p); err != nil {
			cacheTrimNote("%s not removed: %v", name, err)
			return
		}
		removed = append(removed, name)
		freed += n
	}
	// archive/vessels is a container of archived deckhand folders, not a run:
	// its own mtime is fresh whenever one is added, so look at its entries (a
	// keeper's or a keeper's child's archived folder stays).
	var trimArchive func(dir, rel string)
	trimArchive = func(dir, rel string) {
		ents, _ := os.ReadDir(dir)
		for _, e := range ents {
			p, name := filepath.Join(dir, e.Name()), rel+"/"+e.Name()
			if rel == "archive" && e.Name() == "vessels" && e.IsDir() {
				trimArchive(p, name)
			} else if rel != "archive" && (never[e.Name()] || strings.Contains(e.Name(), ".")) {
				continue
			} else if fi, err := e.Info(); err == nil && now.Sub(fi.ModTime()) >= archiveKeep {
				drop(p, name)
			}
		}
	}
	trimArchive(filepath.Join(home, "archive"), "archive")
	vessels := filepath.Join(home, "vessels")
	ents, _ := os.ReadDir(vessels)
	for _, e := range ents {
		if dir := filepath.Join(vessels, e.Name()); e.IsDir() && endedDeckhand(dir, e.Name(), never, now) {
			drop(dir, "vessels/"+e.Name())
		}
	}
	return removed, freed
}

// endedDeckhand is whether the vessel folder dir (named name) is a deckhand's
// that ended: kind deckhand (or, without vessel.toml, an old chore.toml or
// work-only folder), no run/live.lock whose owner lives, no change for
// deckhandKeep. A dead owner's lock goes with the folder.
func endedDeckhand(dir, name string, never map[string]bool, now time.Time) bool {
	if never[name] || strings.Contains(name, ".") {
		return false
	}
	lock := filepath.Join(dir, "run", "live.lock")
	if b, err := os.ReadFile(lock); err == nil {
		if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err != nil || lockOwnerAlive(lock, pid) {
			return false // a live lock, or no telling
		}
	} else if !os.IsNotExist(err) {
		return false // no telling
	}
	var m struct {
		Vessel struct{ Kind string } `toml:"vessel"`
	}
	if _, err := os.Stat(filepath.Join(dir, "vessel.toml")); os.IsNotExist(err) {
		// Old kinds keep a day: work/ may hold edits no git check sees.
		return oldDeckhandFolder(dir) && now.Sub(lastChange(dir)) >= archiveKeep
	} else if _, err := toml.DecodeFile(filepath.Join(dir, "vessel.toml"), &m); err != nil || m.Vessel.Kind != "deckhand" {
		return false
	}
	return now.Sub(lastChange(dir)) >= deckhandKeep
}

// oldDeckhandFolder is whether dir, without a vessel.toml, is an old-format
// chore (has chore.toml) or a half-removed leftover (only a work folder).
func oldDeckhandFolder(dir string) bool {
	if _, err := os.Stat(filepath.Join(dir, "chore.toml")); err == nil {
		return true
	}
	ents, err := os.ReadDir(dir)
	return err == nil && len(ents) == 1 && ents[0].Name() == "work" && ents[0].IsDir()
}

// lastChange is the newest change of dir, its entries and its run/ entries.
func lastChange(dir string) time.Time {
	var last time.Time
	see := func(fi os.FileInfo) {
		if fi.ModTime().After(last) {
			last = fi.ModTime()
		}
	}
	if fi, err := os.Stat(dir); err == nil {
		see(fi)
	}
	for _, d := range []string{dir, filepath.Join(dir, "run")} {
		ents, _ := os.ReadDir(d)
		for _, e := range ents {
			if fi, err := e.Info(); err == nil {
				see(fi)
			}
		}
	}
	return last
}

// removeTree removes p; read-only files (git's objects on Windows) are made
// writable when the first try fails.
func removeTree(p string) error {
	if os.RemoveAll(p) == nil {
		return nil
	}
	_ = filepath.WalkDir(p, func(f string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			_ = os.Chmod(f, 0o666)
		}
		return nil
	})
	return os.RemoveAll(p)
}

func noteFilesTrim(removed []string, freed int64) {
	if len(removed) > 0 {
		cacheTrimNote("removed %.1f GB: %s", float64(freed)/(1<<30), strings.Join(removed, " "))
	}
}

// trimNow is 'maren tide --trim': the daily trim once, now: maren's files,
// and the Go build cache when over cacheLimit and no tide builds.
func trimNow() error {
	removed, freed := trimMarenFiles(config.Home(), time.Now())
	noteFilesTrim(removed, freed)
	for _, r := range removed {
		info("removed %s", r)
	}
	info("freed %.1f GB in ~/.maren", float64(freed)/(1<<30))
	if tideBuilding() {
		info("a tide builds: the Go build cache is left")
		return nil
	}
	cleanBuildCache()
	return nil
}

// cleanBuildCache empties the Go build cache when it is over cacheLimit.
func cleanBuildCache() {
	goBin, err := goTool()
	if err != nil {
		return
	}
	out, err := exec.Command(goBin, "env", "GOCACHE").Output()
	dir := strings.TrimSpace(string(out))
	if err != nil || dir == "" || dir == "off" {
		return
	}
	size := dirSize(dir)
	_ = os.MkdirAll(tideDir(), 0o755)
	_ = os.WriteFile(cacheTrimFile(), []byte(time.Now().Format(time.RFC3339)), 0o644)
	if size <= cacheLimit {
		return
	}
	unlock, err := lockLanding() // a landing that starts now waits for the clean
	if err != nil {
		cacheTrimNote("cache %.1f GB, not cleaned: %v", float64(size)/(1<<30), err)
		return
	}
	defer unlock()
	if out, err := exec.Command(goBin, "clean", "-cache").CombinedOutput(); err != nil {
		cacheTrimNote("cache %.1f GB, go clean -cache failed: %v %s", float64(size)/(1<<30), err, oneLineText(string(out)))
		return
	}
	cacheTrimNote("go build cache was %.1f GB (over %d GB): cleaned", float64(size)/(1<<30), cacheLimit>>30)
}
