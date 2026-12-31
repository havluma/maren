package testmain

import (
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestMain(m *testing.M) { os.Exit(Split(m)) }

// Each test process has a home of its own (under Split, each worker).
func TestEachProcessHasItsOwnHome(t *testing.T) {
	home := os.Getenv("MAREN_HOME")
	if home == "" || os.Getenv("MAREN_HOME") != home {
		t.Fatalf("homes: %q %q", home, os.Getenv("MAREN_HOME"))
	}
	if fi, err := os.Stat(home); err != nil || !fi.IsDir() {
		t.Fatalf("no home folder: %v", err)
	}
	if os.Getenv("MAREN_TEST_QUIET_GIT") != "1" {
		t.Error("git is not kept quiet")
	}
}

func TestFixtureIsMadeOnce(t *testing.T) {
	var made atomic.Int32
	build := func(dir string) error {
		made.Add(1)
		return os.WriteFile(filepath.Join(dir, "f.txt"), []byte("x"), 0o644)
	}
	var wg sync.WaitGroup
	dirs := make([]string, 8)
	for i := range dirs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			d, err := Fixture("once", build)
			if err != nil {
				t.Error(err)
			}
			dirs[i] = d
		}()
	}
	wg.Wait()
	if made.Load() != 1 {
		t.Errorf("made %d times", made.Load())
	}
	for _, d := range dirs {
		if d != dirs[0] {
			t.Fatalf("dirs %q", dirs)
		}
	}
	to := t.TempDir()
	if err := CopyFixture(to, "once", build); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(to, "f.txt")); string(b) != "x" {
		t.Errorf("copy: %q", b)
	}
	if _, err := os.Stat(filepath.Join(to, ".made")); err == nil {
		t.Error("the mark came along")
	}
}

func TestTrimTail(t *testing.T) {
	for in, want := range map[string]string{
		"=== RUN   TestA\n--- PASS: TestA (0.00s)\nPASS\n":             "=== RUN   TestA\n--- PASS: TestA (0.00s)\n",
		"\x16=== RUN   TestA\n\x16--- FAIL: TestA (0.00s)\n\x16FAIL\n": "\x16=== RUN   TestA\n\x16--- FAIL: TestA (0.00s)\n",
		"testing: warning: no tests to run\nPASS\n":                    "",
		"PASS\r\n":                         "",
		"panic: boom\n\ngoroutine 1\nFAIL": "panic: boom\n\ngoroutine 1\n",
		"a line\nwithout end":              "a line\nwithout end\n",
	} {
		if got := trimTail(in); got != want {
			t.Errorf("trimTail(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTestlogJoinsTheWorkers(t *testing.T) {
	tmp := t.TempDir()
	for i, log := range []string{"# test log\ngetenv HOME\nopen /a\n", "# test log\ngetenv HOME\nstat /b\n"} {
		dir := filepath.Join(tmp, "w"+string(rune('0'+i)))
		_ = os.MkdirAll(dir, 0o755)
		_ = os.WriteFile(filepath.Join(dir, "testlog.txt"), []byte(log), 0o644)
	}
	out := filepath.Join(tmp, "testlog.txt")
	writeTestlog(out, tmp, 3) // the third worker wrote none
	b, _ := os.ReadFile(out)
	want := "# test log\ngetenv " + splitEnv + "\ngetenv " + workersEnv + "\ngetenv HOME\nopen /a\nstat /b\n"
	if string(b) != want {
		t.Errorf("testlog:\n%s\nwant:\n%s", b, want)
	}
}

func TestSlowSkipsInShort(t *testing.T) {
	ran := false
	t.Run("slow", func(t *testing.T) {
		Slow(t, "a test")
		ran = true
	})
	if ran == testing.Short() {
		t.Errorf("ran %v in a short run %v", ran, testing.Short())
	}
}

func TestWorkerFlags(t *testing.T) {
	for _, a := range args() {
		if strings.HasPrefix(a, "-test.run=") || strings.HasPrefix(a, "-test.testlogfile=") || strings.HasPrefix(a, "-test.parallel=") {
			t.Errorf("a worker got %s", a)
		}
	}
}

// helper tests for TestSplitReportsEachTest: they run only in the test
// binary it starts.
func TestHelperFails(t *testing.T) {
	helperOnly(t)
	t.Log("said before failing")
	t.Fatal("boom")
}

func TestHelperPasses(t *testing.T) {
	helperOnly(t)
	if os.Getenv("MAREN_HOME") == os.Getenv("MAREN_TESTMAIN_PARENT_HOME") {
		t.Fatal("the worker has its parent's home")
	}
}

func helperOnly(t *testing.T) {
	if os.Getenv("MAREN_TESTMAIN_HELPER") != "1" {
		t.Skip("a helper for TestSplitReportsEachTest")
	}
}

// The test binary as a parent: each helper runs in a worker, their output
// comes through whole, the run fails once, at the end.
func TestSplitReportsEachTest(t *testing.T) {
	Slow(t, "starts the test binary")
	if os.Getenv("MAREN_TESTMAIN_HELPER") == "1" {
		t.Skip("in the helper run")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	c := exec.Command(self, "-test.run=^TestHelper", "-test.v=true")
	for _, e := range os.Environ() {
		if !strings.HasPrefix(e, WorkerEnv+"=") {
			c.Env = append(c.Env, e)
		}
	}
	c.Env = append(c.Env, "MAREN_TESTMAIN_HELPER=1", "MAREN_TESTMAIN_PARENT_HOME="+os.Getenv("MAREN_HOME"), splitEnv+"=1")
	b, err := c.CombinedOutput()
	out := string(b)
	if err == nil {
		t.Errorf("a failing test, but the run passed:\n%s", out)
	}
	for _, want := range []string{"=== RUN   TestHelperFails", "said before failing", "--- FAIL: TestHelperFails", "--- PASS: TestHelperPasses"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in:\n%s", want, out)
		}
	}
	if !strings.HasSuffix(out, "\nFAIL\n") || strings.Count(out, "\nFAIL\n") != 1 {
		t.Errorf("one FAIL at the end:\n%s", out)
	}
	if strings.Contains(out, "\nPASS\n") {
		t.Errorf("a worker's PASS came through:\n%s", out)
	}
}

// A port nobody can listen on and nobody answers on is not a held slot.
func TestUnusablePortIsNotHeld(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	if got, held := listenPort(port); got != nil || !held {
		t.Errorf("a listened port: %v held %v", got, held)
	}
	l.Close()
	got, held := listenPort(port)
	if got == nil || held {
		t.Fatalf("a free port: %v held %v", got, held)
	}
	got.Close()
}

// TestHelperLeavesAProcess leaves a process holding the output behind.
func TestHelperLeavesAProcess(t *testing.T) {
	helperOnly(t)
	if os.Getenv("MAREN_TESTMAIN_LEAVE") != "1" {
		t.Skip("only for TestLeftProcessDoesNotHang")
	}
	self, _ := os.Executable()
	c := exec.Command(self, "-test.run=^TestHelperSleeps$")
	c.Env = append(os.Environ(), WorkerEnv+"=1", "MAREN_TESTMAIN_SLEEP=1")
	c.Stdout = os.Stdout
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(os.Getenv("MAREN_TESTMAIN_PID"), []byte(strconv.Itoa(c.Process.Pid)), 0o644)
}

func TestHelperSleeps(t *testing.T) {
	if os.Getenv("MAREN_TESTMAIN_SLEEP") != "1" {
		t.Skip("a helper process")
	}
	time.Sleep(time.Minute)
}

// A worker that passes but leaves a process holding its output is not
// waited for until that process ends, and does not fail.
func TestLeftProcessDoesNotHang(t *testing.T) {
	Slow(t, "starts the test binary")
	if os.Getenv("MAREN_TESTMAIN_HELPER") == "1" {
		t.Skip("in the helper run")
	}
	self, _ := os.Executable()
	pidFile := filepath.Join(t.TempDir(), "pid")
	c := exec.Command(self, "-test.run=^TestHelper(LeavesAProcess|Passes)$")
	for _, e := range os.Environ() {
		if !strings.HasPrefix(e, WorkerEnv+"=") {
			c.Env = append(c.Env, e)
		}
	}
	c.Env = append(c.Env, "MAREN_TESTMAIN_HELPER=1", "MAREN_TESTMAIN_LEAVE=1", "MAREN_TESTMAIN_PID="+pidFile, splitEnv+"=1")
	start := time.Now()
	out, err := c.CombinedOutput()
	if b, _ := os.ReadFile(pidFile); len(b) > 0 {
		if pid, _ := strconv.Atoi(string(b)); pid > 0 {
			if p, perr := os.FindProcess(pid); perr == nil {
				_ = p.Kill()
			}
		}
	}
	if err != nil {
		t.Errorf("the run failed: %v\n%s", err, out)
	}
	if d := time.Since(start); d > 40*time.Second {
		t.Errorf("waited %v for the left process", d)
	}
}

// A run within a worker takes no slot of its own, even when all are held
// (its worker holds one of them).
func TestNoSlotWithinAWorker(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip(err)
	}
	defer l.Close()
	t.Setenv("MAREN_TEST_SLOT_PORT", strconv.Itoa(l.Addr().(*net.TCPAddr).Port))
	t.Setenv("MAREN_TEST_SLOTS", "1")
	t.Setenv(slottedEnv, "1")
	done := make(chan io.Closer, 1)
	go func() { done <- takeSlot() }()
	select {
	case s := <-done:
		_ = s.Close()
	case <-time.After(5 * time.Second):
		t.Fatal("waited for a slot within a worker")
	}
}

// An island's variables are gone, the home and test settings stay (#235).
func TestClearIsland(t *testing.T) {
	t.Setenv("MAREN_SESSION", "maren/issue-1")
	t.Setenv("MAREN_WORKTREE", "/w")
	t.Setenv("MAREN_IN_CONSOLE", "1")
	t.Setenv("MAREN_HOME", "/h")
	ClearIsland()
	for _, k := range []string{"MAREN_SESSION", "MAREN_WORKTREE", "MAREN_IN_CONSOLE"} {
		if _, set := os.LookupEnv(k); set {
			t.Errorf("%s still set", k)
		}
	}
	if os.Getenv("MAREN_HOME") != "/h" {
		t.Error("the home was cleared")
	}
}
