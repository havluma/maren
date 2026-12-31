package cmd

import (
	"debug/buildinfo"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime/debug"
	"time"
)

// The oar program (oar login, oar run) and the vessel command are installed
// beside maren by the tide, the same way maren is: built from maren's own
// source (the oar is a module maren uses), so it is always the oar maren is
// built with, and put in place when the new maren is applied. An oar of
// another version is replaced (19 Nov: an oar from the day before did not
// know --turn and every harbor turn as a process failed).

// oarModule is the oar's module path (maren's go.mod).
const oarModule = "github.com/havluma/oar"

func tideOarNext() string { return filepath.Join(tideDir(), exeName("oar-next")) }

// oarVersionOf is the oar module version the program at bin was built from
// ("" when it cannot be read).
func oarVersionOf(bin string) string {
	_, v := oarOfBin(bin)
	return v
}

// oarOfBin is the oar module path and version the program at bin was built
// from ("" when they cannot be read).
func oarOfBin(bin string) (string, string) {
	info, err := buildinfo.ReadFile(bin)
	if err != nil {
		return "", ""
	}
	return oarDep(info)
}

// oarDepVersion is the oar version in info: the program's own module when
// it is the oar, else the oar it uses (a replacement's version when
// replaced).
func oarDepVersion(info *debug.BuildInfo) string {
	_, v := oarDep(info)
	return v
}

// isOarModule says whether p is the oar's module: oarModule, or the oar
// under another owner (a maren from before a move of the module must
// still find the oar in the maren it brings, or it keeps the old oar and
// the new maren refuses it).
func isOarModule(p string) bool {
	return p == oarModule || path.Base(p) == "oar"
}

// oarDep is the oar module path and version in info ("" when none).
func oarDep(info *debug.BuildInfo) (string, string) {
	if info == nil {
		return "", ""
	}
	if isOarModule(info.Main.Path) && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Path, info.Main.Version
	}
	mod, ver := "", ""
	for _, d := range info.Deps {
		if !isOarModule(d.Path) || (mod == oarModule && d.Path != oarModule) {
			continue
		}
		mod, ver = d.Path, d.Version
		if d.Replace != nil {
			ver = d.Replace.Version
		}
	}
	return mod, ver
}

// ownOarVersion is the oar version this maren is built with.
var ownOarVersion = func() string {
	info, _ := debug.ReadBuildInfo()
	return oarDepVersion(info)
}

// oarFits reports whether the oar at bin is the one this maren is built
// with (an oar of another version may not know what maren asks of it).
func oarFits(bin string) bool {
	if bin == "" {
		return false
	}
	want := ownOarVersion()
	return want != "" && oarVersionOf(bin) == want
}

// The vessel command (havluma/vessel's cmd/vessel) runs every agent turn
// and every vessel's round (vessel run --turn, vessel run): the oar is its
// engine, inside it. The tide builds it from maren's own source too (a tool
// in maren's go.mod), with the same oar, and puts it beside maren as it puts
// the oar there: the captain has `vessel` on his PATH from maren's folder.
const vesselModule = "github.com/havluma/vessel"

func tideVesselNext() string { return filepath.Join(tideDir(), exeName("vessel-next")) }

// tideBuildOf is what a program beside maren must share with the new maren
// to stay: its oar, and for the vessel command its vessel too (24 Nov: a new
// vessel on the same oar was never built, so the old one stayed).
func tideBuildOf(bin, name string) string {
	v := oarVersionOf(bin)
	if name != "vessel" || v == "" {
		return v
	}
	info, err := buildinfo.ReadFile(bin)
	if err != nil {
		return ""
	}
	if info.Main.Path == vesselModule {
		return v + " vessel " + info.Main.Version
	}
	for _, d := range info.Deps {
		if d.Path == vesselModule {
			return v + " vessel " + d.Version
		}
	}
	return v
}

// tideProgram is a program the tide builds and puts beside maren.
type tideProgram struct {
	name string // its file name without .exe
	pkg  string // the package to build
	next string // where the tide prepares it
}

// tidePrograms are the oar and the vessel command, for the oar module mod.
func tidePrograms(mod string) []tideProgram {
	return []tideProgram{
		{"oar", mod + "/cmd/oar", tideOarNext()},
		{"vessel", vesselModule + "/cmd/vessel", tideVesselNext()},
	}
}

// besideMaren is the program name beside the running maren ("" when none).
func besideMaren(name string) string {
	if exe, err := runningExe(); err == nil {
		if p := filepath.Join(filepath.Dir(exe), exeName(name)); exists(p) {
			return p
		}
	}
	return ""
}

// prepareOar builds the oar and the vessel command into the tide's folder
// when none is installed beside maren or the installed one is not built
// with the oar the new maren (next) is built with. A failure stops the
// tide: a maren without them could not run the harbor's turns. Each built
// program must report the new maren's oar version, else nothing is swapped.
func prepareOar(goBin, source, next string) error {
	mod, want := oarOfBin(next)
	if want == "" {
		return errorf("the oar version of the new maren cannot be read: not swapped")
	}
	for _, p := range tidePrograms(mod) {
		have := besideMaren(p.name)
		if p.name == "oar" {
			have = oarBin()
		}
		want := tideBuildOf(next, p.name)
		if have != "" && tideBuildOf(have, p.name) == want {
			continue
		}
		tmp := p.next + ".tmp"
		c := exec.Command(goBin, "build", "-o", tmp, p.pkg)
		c.Dir = source
		c.Env = append(os.Environ(), "GOTOOLCHAIN=auto")
		if out, err := c.CombinedOutput(); err != nil {
			_ = os.Remove(tmp)
			return errorf("building the %s failed:\n%s", p.name, string(out))
		}
		if got := tideBuildOf(tmp, p.name); got != want {
			_ = os.Remove(tmp)
			return errorf("the built %s is on oar %q, the new maren needs oar %s: not swapped", p.name, got, want)
		}
		_ = os.Remove(p.next)
		if err := os.Rename(tmp, p.next); err != nil {
			return err
		}
	}
	return nil
}

// oarBlocksSwap says why next (the prepared maren) may not replace the one
// at cur: its oar version cannot be read, or the oar or the vessel command
// it comes with is neither beside cur nor prepared (the harbor's turns
// would not start). "" when it may.
func oarBlocksSwap(cur, next string) string {
	want := oarVersionOf(next)
	if want == "" {
		return "the oar version of the new maren cannot be read: not swapped"
	}
	for _, p := range tidePrograms(oarModule) {
		want := tideBuildOf(next, p.name)
		if exists(p.next) && tideBuildOf(p.next, p.name) == want {
			continue
		}
		to := filepath.Join(filepath.Dir(cur), exeName(p.name))
		if exists(to) && tideBuildOf(to, p.name) == want {
			continue
		}
		return "the " + p.name + " for the new maren (oar " + want + ") is not prepared and the one beside maren is another: not swapped"
	}
	return ""
}

// installOar puts the prepared oar and vessel command beside the maren at
// cur.
func installOar(cur string) error {
	for _, p := range tidePrograms(oarModule) {
		if err := installProgram(cur, p); err != nil {
			return err
		}
	}
	return nil
}

// installProgram puts a prepared program beside the maren at cur: where
// none is, or in place of one of another version (moved aside first: a
// running one cannot be overwritten on Windows, but it can be renamed and
// goes on).
func installProgram(cur string, p tideProgram) error {
	to := filepath.Join(filepath.Dir(cur), exeName(p.name))
	if !exists(p.next) {
		return nil
	}
	aside := ""
	if exists(to) {
		if v := tideBuildOf(to, p.name); v != "" && v == tideBuildOf(p.next, p.name) {
			_ = os.Remove(p.next)
			return nil
		}
		aside = to + ".old"
		_ = os.Remove(aside) // one still running stays; the next name is used
		if exists(aside) {
			aside = to + ".old-" + time.Now().Format("20060102-150405")
		}
		if err := os.Rename(to, aside); err != nil {
			return errorf("could not move the %s aside: %w", p.name, err)
		}
	}
	if err := copyExe(p.next, to); err != nil {
		_ = os.Remove(to)
		if aside != "" {
			_ = os.Rename(aside, to)
		}
		return errorf("could not put the new %s in place: %w", p.name, err)
	}
	_ = os.Remove(p.next)
	return nil
}
