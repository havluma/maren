package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"time"
)

// A tide used to start the new console as a child of the old one, which
// then waited for it: after many tides the consoles stood in a chain, one
// per tide, all alive (#218). Now the first console of a terminal keeps it
// (the keeper): it starts the console that works as its child, and at a
// tide that console ends with tideExit and the keeper starts the new maren.
// So a terminal has one keeper and one console, whatever the tides.

// keeperEnv holds the pid of the keeper, for the console it started.
const keeperEnv = "MAREN_CONSOLE_KEEPER"

// tideExit is the exit code of a kept console that ends for a tide.
const tideExit = 75

// keptBy is the pid of this console's keeper ("" when it has none). It is
// taken out of the environment at start, so nothing the console starts
// takes it for its own.
var keptBy string

func takeKeeper() {
	keptBy = os.Getenv(keeperEnv)
	_ = os.Unsetenv(keeperEnv)
}

// kept reports whether a keeper started this console.
func kept() bool { return keptBy != "" }

// restartAsNew runs the console again as the maren the tide brought in.
// A kept console only ends (its keeper starts the new one). Otherwise this
// maren becomes the keeper: it stays, as the parent the terminal waits on
// (Windows cannot replace a running program, and if it left the shell
// would take the keyboard back), and starts the console again at every
// tide. It does not read the keyboard while it waits (the console asks for
// a restart only after its input has stopped). If the new maren does not
// even start, the previous one comes back and runs.
func restartAsNew() error {
	if kept() {
		os.Exit(tideExit)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	run := func() (int, time.Duration) {
		start := time.Now()
		c := exec.Command(exe, os.Args[1:]...)
		c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
		c.Env = append(os.Environ(), keeperEnv+"="+strconv.Itoa(os.Getpid()))
		if err := c.Run(); err != nil {
			if ee, ok := err.(*exec.ExitError); ok {
				return ee.ExitCode(), time.Since(start)
			}
			return 1, time.Since(start)
		}
		return 0, time.Since(start)
	}
	quick := 0 // tides one right after the other: something is wrong
	for {
		code, took := run()
		if code != 0 && code != tideExit && took < 5*time.Second {
			fmt.Println(say("maren: the new maren did not start; bringing the previous one back"))
			if rollbackTide() == nil {
				code, took = run()
			}
		}
		if code == tideExit && took < 10*time.Second {
			quick++
		} else {
			quick = 0
		}
		if code != tideExit || quick >= 3 {
			os.Exit(code)
		}
	}
}
