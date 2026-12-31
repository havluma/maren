// Package testmain is what maren's TestMain functions run (#138).
//
// Run gives the test process a throw-away maren home and keeps git quick.
// Split does the same, and runs each top-level test in a worker process of
// its own, side by side: maren reads its home (config.Home) and much else
// from the environment and from package variables that tests replace, so
// its tests cannot simply call t.Parallel (they would see each other's
// homes and fakes); a process per test gives each its own.
//
// Use it from TestMain, after any code that lets the test binary stand in
// for another program (a fake ssh, agent or maren):
//
//	func TestMain(m *testing.M) { os.Exit(testmain.Split(m)) }
//
// Split lists the tests (-test.list), starts them ("<test binary>
// -test.run=^TestX$" and the other flags as given), slowest first as timed
// last time, and writes each worker's output whole when it ends, so go test
// (and go test -json) read it as if one process had run them all; what the
// workers read goes into go test's cache key. It runs the tests in one
// process, like Run, when a run pattern names subtests (A/B), for -list,
// benchmarks, fuzzing, coverage and profiles, and when MAREN_TEST_SPLIT=0.
// Workers of all test runs on the machine share MAREN_TEST_SLOTS slots (by
// default half the CPUs); -parallel or MAREN_TEST_WORKERS limits one
// package's workers.
package testmain

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"hash/fnv"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// WorkerEnv set to "1" makes Run and Split run the tests in this process
// as they are, as in a worker: set it for a test binary a test starts as a
// helper process (it then skips listing the tests and making a home).
const WorkerEnv = "MAREN_TEST_WORKER"

const (
	workerEnv   = WorkerEnv
	splitEnv    = "MAREN_TEST_SPLIT"    // "0": all tests in one process
	workersEnv  = "MAREN_TEST_WORKERS"  // how many workers at a time
	fixturesEnv = "MAREN_TEST_FIXTURES" // the folder of the shared fixtures
	slottedEnv  = "MAREN_TEST_SLOTTED"  // "1": runs within a worker's slot
)

// Run runs the tests of m in this process and returns the exit code. The
// process gets a maren home of its own (MAREN_HOME), so no test
// reaches the real one even when it forgets to set one; git is kept quick
// (QuietGit) and shared fixtures (Fixture) are removed at the end.
func Run(m *testing.M) int {
	return run(m, false)
}

// Split is Run with each top-level test in a worker process of its own,
// side by side (see the package comment). It is for a package whose tests
// take long one after the other (./cmd); in a quick package, the processes
// cost more than they win.
func Split(m *testing.M) int {
	return run(m, true)
}

func run(m *testing.M, wantSplit bool) int {
	if !flag.Parsed() {
		flag.Parse()
	}
	QuietGit()
	if os.Getenv(workerEnv) == "1" {
		// the parent gave it a home, the fixtures folder and an
		// environment without the island's variables; a helper a test
		// starts keeps what the test set on purpose
		return m.Run()
	}
	ClearIsland()
	tmp, err := os.MkdirTemp("", "maren-test-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "testmain:", err)
		return 1
	}
	defer os.RemoveAll(tmp)
	_ = os.Setenv(fixturesEnv, filepath.Join(tmp, "fixtures"))
	var tests []string
	if wantSplit && os.Getenv(splitEnv) != "0" && splittable() {
		if tests, err = list(); err != nil {
			fmt.Fprintf(os.Stderr, "testmain: %v; running the tests in one process\n", err)
		}
	}
	if len(tests) < 2 {
		home := filepath.Join(tmp, "home")
		_ = os.MkdirAll(home, 0o755)
		setHome(home)
		return m.Run()
	}
	return split(tests, tmp)
}

// islandVars are what maren sets for an island, a chore or the console
// (app.go, chore.go, island.go): a test run inside one would read them
// and act as if it were that island (#235).
var islandVars = []string{"SESSION", "WORKTREE", "REPO", "IN_CONSOLE", "INTERNAL", "ISLAND", "CHORE", "TUI", "ORIGIN",
	"HARBOR_LOOKING"}

// ClearIsland unsets the island's MAREN_* variables in this
// process, so the tests pass inside an island as they do outside. Run and
// Split call it.
func ClearIsland() {
	for _, v := range islandVars {
		_ = os.Unsetenv("MAREN_" + v)
	}
}

func setHome(home string) {
	_ = os.Setenv("MAREN_HOME", home)
}

// QuietGit keeps git quick in tests: no background maintenance or gc after
// each commit, fetch and push (a process each, for nothing in a throwaway
// repo), no fsmonitor daemon and no signing. The settings reach every git
// (and maren) the tests start, through GIT_CONFIG_*. Run calls it.
func QuietGit() {
	if os.Getenv("MAREN_TEST_QUIET_GIT") == "1" {
		return // set already (a worker, or a second call)
	}
	n, _ := strconv.Atoi(os.Getenv("GIT_CONFIG_COUNT"))
	for _, kv := range [][2]string{{"maintenance.auto", "false"}, {"gc.auto", "0"}, {"core.fsmonitor", "false"}, {"commit.gpgsign", "false"}} {
		_ = os.Setenv("GIT_CONFIG_KEY_"+strconv.Itoa(n), kv[0])
		_ = os.Setenv("GIT_CONFIG_VALUE_"+strconv.Itoa(n), kv[1])
		n++
	}
	_ = os.Setenv("GIT_CONFIG_COUNT", strconv.Itoa(n))
	_ = os.Setenv("MAREN_TEST_QUIET_GIT", "1")
	directGit()
}

// directGit puts the folder of the real git.exe first on PATH when git is the
// small launcher of Git for Windows (cmd\git.exe, which starts
// mingw64in\git.exe): every git a test starts is then one process, not two
// (about 40% less time for each, and the tests start thousands).
func directGit() {
	if runtime.GOOS != "windows" {
		return
	}
	p, err := exec.LookPath("git")
	if err != nil {
		return
	}
	real := filepath.Join(filepath.Dir(filepath.Dir(p)), "mingw64", "bin")
	if _, err := os.Stat(filepath.Join(real, "git.exe")); err != nil || !strings.EqualFold(filepath.Base(filepath.Dir(p)), "cmd") {
		return
	}
	_ = os.Setenv("PATH", real+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// Slow skips t in a short run (go test -short): an end-to-end test, or one
// that starts many git or maren processes. CI and the tide run them all.
func Slow(t testing.TB, why string) {
	t.Helper()
	if testing.Short() {
		t.Skip("slow (-short): " + why)
	}
}

// E2E skips t unless MAREN_E2E=1: an end-to-end test that builds or starts
// maren itself (processes, go build). The nightly run sets it; go test
// (and CI) leave these out so the package's tests stay quick.
func E2E(t testing.TB, why string) {
	t.Helper()
	if os.Getenv("MAREN_E2E") != "1" {
		t.Skip("end to end (set MAREN_E2E=1, nightly): " + why)
	}
}

// Fixture returns a folder made once per test run by build and shared by
// all tests and workers of the package: a test copies it (os.CopyFS) rather
// than making it again. build gets an empty folder to fill. Folders are
// kept until the run ends; a test must not change one.
func Fixture(name string, build func(dir string) error) (string, error) {
	root := os.Getenv(fixturesEnv)
	if root == "" {
		return "", errors.New("testmain.Fixture: the package's TestMain does not use testmain.Run or Split")
	}
	fixtureMu.Lock()
	defer fixtureMu.Unlock()
	dir := filepath.Join(root, name)
	if _, err := os.Stat(filepath.Join(dir, ".made")); err == nil {
		return dir, nil
	}
	// one worker makes it while the others wait (a port as the lock, see
	// takeSlot), so it is made once rather than by all at the same time
	if l := lockPort(root + "\x00" + name); l != nil {
		defer l.Close()
		if _, err := os.Stat(filepath.Join(dir, ".made")); err == nil {
			return dir, nil
		}
	}
	// made aside, then moved in place: should another make it all the
	// same, the first one in wins
	if err := os.MkdirAll(root, 0o755); err != nil {
		return "", err
	}
	aside, err := os.MkdirTemp(root, name+".making-")
	if err != nil {
		return "", err
	}
	if err := build(aside); err != nil {
		_ = os.RemoveAll(aside)
		return "", fmt.Errorf("fixture %s: %w", name, err)
	}
	if err := os.WriteFile(filepath.Join(aside, ".made"), nil, 0o644); err != nil {
		_ = os.RemoveAll(aside)
		return "", err
	}
	if err := os.Rename(aside, dir); err != nil {
		_ = os.RemoveAll(aside)
		if _, serr := os.Stat(filepath.Join(dir, ".made")); serr != nil {
			return "", err
		}
	}
	return dir, nil
}

var fixtureMu sync.Mutex

// CopyFixture copies the fixture name (made by build, see Fixture) into dir.
func CopyFixture(dir, name string, build func(dir string) error) error {
	src, err := Fixture(name, build)
	if err != nil {
		return err
	}
	if err := os.CopyFS(dir, os.DirFS(src)); err != nil {
		return err
	}
	return os.Remove(filepath.Join(dir, ".made"))
}

// in-process only for these flags (when set to something other than off)
var inProcessFlags = []string{"test.list", "test.bench", "test.fuzz", "test.fuzzworker", "test.coverprofile", "test.gocoverdir",
	"test.cpuprofile", "test.memprofile", "test.blockprofile", "test.mutexprofile", "test.trace"}

func splittable() bool {
	for _, n := range inProcessFlags {
		f := flag.Lookup(n)
		if f == nil {
			continue
		}
		if v := f.Value.String(); v != "" && v != f.DefValue && v != "false" {
			return false
		}
	}
	// a pattern for subtests (A/B) cannot be split by top-level name
	if f := flag.Lookup("test.run"); f != nil && strings.Contains(f.Value.String(), "/") {
		return false
	}
	return true
}

// list asks the test binary for the tests (and examples) the run pattern
// matches.
func list() ([]string, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	pattern := "."
	if f := flag.Lookup("test.run"); f != nil && f.Value.String() != "" {
		pattern = f.Value.String()
	}
	c := exec.Command(self, "-test.list="+pattern)
	c.WaitDelay = pipeWait
	c.Env = append(os.Environ(), workerEnv+"=1")
	out, err := c.Output()
	if err != nil {
		return nil, fmt.Errorf("listing the tests: %v", err)
	}
	var tests []string
	for _, l := range strings.Split(string(out), "\n") {
		l = strings.TrimSpace(l)
		if strings.HasPrefix(l, "Test") || strings.HasPrefix(l, "Example") {
			tests = append(tests, l)
		}
	}
	return tests, nil
}

// args are the flags for a worker: those set, but the run pattern and the
// ones the parent handles itself.
func args() []string {
	var a []string
	flag.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "test.run", "test.parallel", "test.testlogfile":
			return
		}
		a = append(a, "-"+f.Name+"="+f.Value.String())
	})
	return a
}

func workers() int {
	n := runtime.GOMAXPROCS(0)
	if f := flag.Lookup("test.parallel"); f != nil {
		if p, err := strconv.Atoi(f.Value.String()); err == nil && p > 0 {
			n = p
		}
	}
	if v, err := strconv.Atoi(os.Getenv(workersEnv)); err == nil && v > 0 {
		n = v
	}
	return n
}

// the last lines a worker writes, which the parent writes once for all
var tailLine = regexp.MustCompile(`^\x16?(PASS|FAIL|ok\s.*|testing: warning: no tests to run)$`)

func split(tests []string, tmp string) int {
	self, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, "testmain:", err)
		return 1
	}
	failfast := false
	if f := flag.Lookup("test.failfast"); f != nil {
		failfast = f.Value.String() == "true"
	}
	prefix := ""
	if f := flag.Lookup("test.v"); f != nil && f.Value.String() == "test2json" {
		prefix = "\x16"
	}
	testlog := ""
	if f := flag.Lookup("test.testlogfile"); f != nil {
		testlog = f.Value.String()
	}
	base := args()
	took := loadTimes()
	// the slowest first (as last time), so none is left to run alone at the end
	slices.SortStableFunc(tests, func(a, b string) int { return cmp.Compare(took[b], took[a]) })
	var (
		mu     sync.Mutex
		failed bool
		next   int
		wg     sync.WaitGroup
	)
	take := func() (int, bool) {
		mu.Lock()
		defer mu.Unlock()
		if next >= len(tests) || (failfast && failed) {
			return 0, false
		}
		next++
		return next - 1, true
	}
	for range min(workers(), len(tests)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				i, ok := take()
				if !ok {
					return
				}
				slot := takeSlot()
				start := time.Now()
				out, bad := one(self, base, tests[i], filepath.Join(tmp, "w"+strconv.Itoa(i)), testlog != "")
				mu.Lock()
				took[tests[i]] = time.Since(start)
				slot.Close()
				failed = failed || bad
				_, _ = os.Stdout.Write(out)
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	saveTimes(took)
	if testlog != "" {
		writeTestlog(testlog, tmp, len(tests))
	}
	if failed {
		fmt.Print(prefix + "FAIL\n")
		return 1
	}
	fmt.Print(prefix + "PASS\n")
	return 0
}

// Workers of all test binaries on the machine share slots, so packages
// tested side by side (go test ./... runs several at a time) and other
// checkouts' test runs do not start more processes together than the
// machine can take: the tests start git and maren a great deal, and too
// many at a time are slower than fewer. A slot is a listening port on the
// loopback address, so it is free again when its process ends, however.
const slotPort = 47610 // the first; MAREN_TEST_SLOT_PORT moves them

// A port that cannot be listened on and that nobody answers on is not
// held but unusable (reserved by Windows, say): it does not count. When
// none of the slots is usable, or none came free in slotWait, the test
// runs without one.
//
// A test run started from within a worker (a test of testmain itself, say)
// takes no slot: its worker holds one already, and waiting for another
// while holding it can starve or block on a machine with few slots.
func takeSlot() io.Closer {
	if os.Getenv(slottedEnv) == "1" {
		return io.NopCloser(nil)
	}
	base := slotPort
	if p, err := strconv.Atoi(os.Getenv("MAREN_TEST_SLOT_PORT")); err == nil && p > 0 {
		base = p
	}
	n := slots()
	deadline := time.Now().Add(slotWait)
	for wait := 10 * time.Millisecond; time.Now().Before(deadline); wait = min(2*wait, 200*time.Millisecond) {
		held := false
		for i := range n {
			l, isHeld := listenPort(base + i)
			if l != nil {
				return l
			}
			held = held || isHeld
		}
		if !held {
			break
		}
		time.Sleep(wait)
	}
	return io.NopCloser(nil)
}

const slotWait = 5 * time.Minute

// pipeWait is how long a worker's output is waited for after it ended.
const pipeWait = 10 * time.Second

// listenPort listens on port of the loopback address. When it cannot, held
// says whether another listens on it (rather than the port being unusable).
func listenPort(port int) (l net.Listener, held bool) {
	addr := "127.0.0.1:" + strconv.Itoa(port)
	if l, err := net.Listen("tcp", addr); err == nil {
		return l, false
	}
	c, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		return nil, false
	}
	_ = c.Close()
	return nil, true
}

// lockPort waits for the lock named key (a port in a range of its own, by
// a hash of key) and returns it; nil if the port is unusable or not had
// in a minute.
func lockPort(key string) io.Closer {
	h := fnv.New32a()
	_, _ = h.Write([]byte(key))
	port := lockPortBase + int(h.Sum32()%lockPorts)
	deadline := time.Now().Add(time.Minute)
	for wait := 10 * time.Millisecond; time.Now().Before(deadline); wait = min(2*wait, 200*time.Millisecond) {
		l, held := listenPort(port)
		if l != nil {
			return l
		}
		if !held {
			return nil
		}
		time.Sleep(wait)
	}
	return nil
}

const lockPortBase, lockPorts = 47710, 64

// slots is how many workers may run at a time on this machine.
func slots() int {
	if v, err := strconv.Atoi(os.Getenv("MAREN_TEST_SLOTS")); err == nil && v > 0 {
		return v
	}
	// half the CPUs: measured on Windows (8 CPUs, #138), ./cmd ran in 97 s
	// with 4 at a time, 111 s with 8 and 190 s with one
	return max(2, runtime.NumCPU()/2)
}

// one runs one test in a worker with a home of its own (in dir) and
// returns its output (without the closing PASS/FAIL) and whether it failed.
func one(self string, base []string, name, dir string, testlog bool) ([]byte, bool) {
	home := filepath.Join(dir, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		return []byte(fmt.Sprintf("--- FAIL: %s\n    testmain: %v\n", name, err)), true
	}
	defer os.RemoveAll(home)
	a := append(append([]string{}, base...), "-test.run=^"+regexp.QuoteMeta(name)+"$")
	if testlog {
		a = append(a, "-test.testlogfile="+filepath.Join(dir, "testlog.txt"))
	}
	c := exec.Command(self, a...)
	env := make([]string, 0, len(os.Environ())+3)
	for _, e := range os.Environ() {
		k, _, _ := strings.Cut(e, "=")
		if strings.EqualFold(k, "MAREN_HOME") {
			continue
		}
		env = append(env, e)
	}
	c.Env = append(env, workerEnv+"=1", slottedEnv+"=1", "MAREN_HOME="+home)
	var buf bytes.Buffer
	c.Stdout, c.Stderr = &buf, &buf
	// a process a test started and left running (a background pi, a
	// detached maren) may hold the output pipe: once the worker has ended,
	// its output is not waited for long
	c.WaitDelay = pipeWait
	err := c.Run()
	if errors.Is(err, exec.ErrWaitDelay) && c.ProcessState != nil && c.ProcessState.Success() {
		err = nil // it passed; only something it left running kept the pipe
	}
	out := trimTail(buf.String())
	if err != nil && !strings.Contains(out, "--- FAIL") && !strings.Contains(out, "panic:") {
		// it ended badly without saying which test (a crash, os.Exit)
		out += fmt.Sprintf("--- FAIL: %s\n    testmain: the worker for %s ended: %v\n", name, name, err)
	}
	return []byte(out), err != nil
}

// trimTail drops a worker's closing lines (PASS, FAIL, ...) from its
// output: the parent writes them once for all.
func trimTail(output string) string {
	lines := strings.SplitAfter(output, "\n")
	for len(lines) > 0 {
		l := strings.TrimRight(lines[len(lines)-1], "\r\n")
		if l != "" && !tailLine.MatchString(l) {
			break
		}
		lines = lines[:len(lines)-1]
	}
	out := strings.Join(lines, "")
	if out != "" && !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	return out
}

// writeTestlog writes what the workers read (environment variables and
// files, for go test's cache) as the log of this process: go test caches a
// result only while those stay the same.
func writeTestlog(path, tmp string, n int) {
	seen := map[string]bool{}
	var b strings.Builder
	b.WriteString("# test log\n") // as testing/internal/testdeps writes it
	add := func(l string) {
		if l != "" && !seen[l] {
			seen[l] = true
			b.WriteString(l + "\n")
		}
	}
	for _, k := range []string{splitEnv, workersEnv} {
		add("getenv " + k)
	}
	for i := range n {
		f, err := os.Open(filepath.Join(tmp, "w"+strconv.Itoa(i), "testlog.txt"))
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
		for sc.Scan() {
			if l := sc.Text(); !strings.HasPrefix(l, "#") {
				add(l)
			}
		}
		f.Close()
	}
	_ = os.WriteFile(path, []byte(b.String()), 0o644)
}

// timesFile keeps how long each test took last time, per test binary, in
// the user's cache folder.
func timesFile() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	self, _ := os.Executable()
	bin := strings.TrimSuffix(filepath.Base(self), ".exe")
	return filepath.Join(dir, "maren-test-times", bin+".json")
}

func loadTimes() map[string]time.Duration {
	took := map[string]time.Duration{}
	if f := timesFile(); f != "" {
		if b, err := os.ReadFile(f); err == nil {
			_ = json.Unmarshal(b, &took)
		}
	}
	return took
}

func saveTimes(took map[string]time.Duration) {
	f := timesFile()
	if f == "" {
		return
	}
	b, err := json.Marshal(took)
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(f), 0o755)
	tmp := f + "." + strconv.Itoa(os.Getpid())
	if os.WriteFile(tmp, b, 0o644) == nil && os.Rename(tmp, f) != nil {
		_ = os.Remove(tmp)
	}
}
