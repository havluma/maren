package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/havluma/vessel"

	"github.com/havluma/maren/internal/config"
)

// The vessels the console listens to: the harbor's own folder, and the ones
// named in the global config's [vessels] table (name = folder). What each says
// (voice.log, carrier messages) shows in the console's stream.

// A child spawned into a folder is named <parent>.<name>.
var vesselName = regexp.MustCompile(`^[A-Za-z0-9_-]+(\.[A-Za-z0-9_-]+)*$`)

// vesselVoice is a vessel the console listens to: its name and its voice file.
type vesselVoice struct {
	Name  string
	Voice string // the voice.log
}

// knownVessels are the vessels to listen to, by name: the harbor first, then
// those of [vessels]. A name in [vessels] may not be "harbor".
func knownVessels() []vesselVoice {
	out := []vesselVoice{{Name: "harbor", Voice: voiceFile(harborDir())}}
	g, err := config.LoadGlobal()
	if err != nil || g == nil {
		return out
	}
	var names []string
	for n := range g.Vessels {
		if n != "harbor" {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	for _, n := range names {
		out = append(out, vesselVoice{Name: n, Voice: voiceFile(config.ExpandHome(g.Vessels[n]))})
	}
	for _, v := range repoVesselVoices() {
		if g.Vessels[v.Name] == "" {
			out = append(out, v)
		}
	}
	for _, n := range remoteNames() {
		if n != "harbor" && g.Vessels[n] == "" {
			out = append(out, vesselVoice{Name: n, Voice: remoteVoiceFile(n)})
		}
	}
	return out
}

// voiceFile is the voice file of the vessel in dir: [content] voice of its
// vessel.toml, else voice.log.
func voiceFile(dir string) string {
	m, _ := readVesselKept(dir) // without a manifest: voice.log
	return m.VoiceFile(dir)
}

// readVesselKept is vessel.Read of dir, kept while its vessel.toml and PURPOSE.md
// stay as they were (size and time): the idle console looks at every vessel each
// second, and parsing each vessel.toml again cost it ~50ms of CPU a look. The
// manifest is shared: read it, do not change it.
func readVesselKept(dir string) (vessel.Manifest, error) {
	key := vesselStamp(dir)
	vesselKept.Lock()
	k, ok := vesselKept.m[dir]
	vesselKept.Unlock()
	if ok && k.stamp == key {
		return k.m, k.err
	}
	m, err := vessel.Read(dir)
	vesselKept.Lock()
	vesselKept.m[dir] = keptVessel{stamp: key, m: m, err: err}
	vesselKept.Unlock()
	return m, err
}

type keptVessel struct {
	stamp string
	m     vessel.Manifest
	err   error
}

var vesselKept = struct {
	sync.Mutex
	m map[string]keptVessel
}{m: map[string]keptVessel{}}

// vesselStamp is the size and time of the files vessel.Read reads in dir.
func vesselStamp(dir string) string {
	s := ""
	for _, f := range []string{"vessel.toml", "PURPOSE.md"} {
		if fi, err := os.Stat(filepath.Join(dir, f)); err == nil {
			s += fmt.Sprintf("%d.%d;", fi.Size(), fi.ModTime().UnixNano())
		} else {
			s += "-;"
		}
	}
	return s
}

// vesselDir is the one lookup of say and live: the folder of the vessel n (a
// name of a folder under <home>/vessels, or a path) when it has PURPOSE.md or
// vessel.toml; "" when there is none.
func vesselDir(n string) string {
	dir := vesselHome(n)
	if _, err := readVesselKept(dir); dir == "" || err != nil {
		return ""
	}
	return dir
}

// vesselHome is where the vessel n lives: a path as it is, a name in
// <home>/vessels ("" for a name that cannot be one).
func vesselHome(n string) string {
	if filepath.IsAbs(n) {
		return filepath.Clean(n)
	}
	if !vesselName.MatchString(n) || n == "harbor" {
		return ""
	}
	return filepath.Join(vesselsDir(), n)
}

// vesselArg is how say names a vessel it is given: a path made absolute, a
// name as it is.
func vesselArg(arg string) string {
	if strings.ContainsAny(arg, `/\`) || arg == "." || arg == ".." {
		if abs, err := filepath.Abs(arg); err == nil {
			return abs
		}
	}
	return arg
}

// repoVesselVoices are the vessels' voices, for the console's stream.
func repoVesselVoices() []vesselVoice {
	ents, _ := os.ReadDir(vesselsDir())
	var out []vesselVoice
	for _, e := range ents { // ReadDir: sorted by name
		if !e.IsDir() {
			continue
		}
		dir := vesselHome(e.Name()) // vesselDir and voiceFile in one read
		if m, err := readVesselKept(dir); dir != "" && err == nil {
			out = append(out, vesselVoice{Name: e.Name(), Voice: m.VoiceFile(dir)})
		}
	}
	return out
}
