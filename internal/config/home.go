package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

// The home folder is ~/.maren, or MAREN_HOME when that is set (sandboxes,
// the tide's checks and tests set it, and must never reach the real home).
const (
	// HomeEnvVar names the data folder.
	HomeEnvVar  = "MAREN_HOME"
	homeDirName = ".maren"
)

// Home returns the data directory: MAREN_HOME when set, else ~/.maren.
func Home() string {
	h := os.Getenv(HomeEnvVar)
	if h == "" {
		h = filepath.Join(userHome(), homeDirName)
	}
	if testing.Testing() {
		guardTestHome(h)
	}
	return h
}

// startTemp is the temp folder the test binary started with: a test that moves
// the user home (USERPROFILE, TMP...) into a temp folder of its own must still
// count as being inside it.
var startTemp = func() string {
	p := os.TempDir()
	if r, err := filepath.EvalSymlinks(p); err == nil {
		p = r
	}
	return filepath.Clean(p)
}()

// guardTestHome stops a test binary from reaching the user's real home: a
// test that empties MAREN_HOME, never sets it, or inherits the real one from
// the shell would read and write the real data folder. (A test that moves
// the user home into a temp folder has a home of its own there.)
func guardTestHome(h string) {
	uh := cleaned(userHome())
	real := filepath.Join(uh, homeDirName)
	if (h == filepath.Join(userHome(), homeDirName) || cleaned(h) == real) && !hasPathPrefix(uh, startTemp) {
		panic("a test would use the real maren home (" + real + "): set MAREN_HOME to t.TempDir() (a TestMain with testmain.Run does it for a package)")
	}
}

// cleaned is p with its links resolved. Home is asked thousands of times in a
// test run, and EvalSymlinks walks the path with a system call for each of its
// parts (slow on Windows), so what it said is kept for the run.
func cleaned(p string) string {
	if r, ok := cleanedPaths.Load(p); ok {
		return r.(string)
	}
	r := p
	if e, err := filepath.EvalSymlinks(p); err == nil {
		r = e
	}
	r = filepath.Clean(r)
	cleanedPaths.Store(p, r)
	return r
}

var cleanedPaths sync.Map

// HomeFromEnv says whether the home comes from MAREN_HOME.
func HomeFromEnv() bool { return os.Getenv(HomeEnvVar) != "" }

func userHome() string {
	uh, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return uh
}

// WithHome returns env with the data folder set to home for a child
// process, and no other value of it.
func WithHome(env []string, home string) []string {
	out := make([]string, 0, len(env)+1)
	for _, e := range env {
		k, _, _ := strings.Cut(e, "=")
		if strings.EqualFold(k, HomeEnvVar) {
			continue
		}
		out = append(out, e)
	}
	return append(out, HomeEnvVar+"="+home)
}

func hasPathPrefix(p, prefix string) bool {
	if len(p) < len(prefix) {
		return false
	}
	head := p[:len(prefix)]
	same := head == prefix
	if runtime.GOOS == "windows" {
		same = strings.EqualFold(head, prefix)
	}
	return same && (len(p) == len(prefix) || p[len(prefix)] == '\\' || p[len(prefix)] == '/')
}

// IsRealHome says whether h is the user's own maren home (the default one in
// the user's folder), however it is written (MAREN_HOME may name it too).
func IsRealHome(h string) bool {
	real := filepath.Join(userHome(), homeDirName)
	if h == real {
		return true
	}
	a, b := cleaned(h), cleaned(real)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// Within says whether p is root or inside it (links and, on Windows, short
// names resolved; case folded there).
func Within(p, root string) bool {
	return hasPathPrefix(cleaned(p), cleaned(root))
}

// IsLink says whether p is a symbolic link or (Windows) a junction.
func IsLink(p string) bool {
	fi, err := os.Lstat(p)
	if err != nil || fi.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0 {
		return false
	}
	_, err = os.Readlink(p)
	return err == nil
}
