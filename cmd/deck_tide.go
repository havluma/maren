package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/havluma/maren/internal/config"
)

// deckLog adds a line to the console's own log (console.log in maren's
// home): the tide's doings, so "why did it not swap" can be read afterwards.
func deckLog(text string) {
	f, err := os.OpenFile(filepath.Join(config.Home(), "console.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s  %s\n", time.Now().Format("2006-01-02 15:04:05"), text)
}

// procStart is when this maren started: a maren exe on disk written later is
// another build (one swapped in by another process, 3 Dec: `maren tide --now`
// from a shell), which the console comes in as, with nothing to swap.
var procStart = time.Now()

// diskTide is the version of a maren put on disk after this one started (""
// none, or a tide waits for the swap): read from tide/changed, never by
// running it (maren --version from the console: 0xc0000142).
func diskTide() string {
	cur, err := runningExe()
	if readyTide() != "" || err != nil {
		return ""
	}
	st, err := os.Stat(cur)
	if err != nil || !st.ModTime().After(procStart) {
		return ""
	}
	b, _ := os.ReadFile(tideChange())
	if v, _, _ := strings.Cut(string(b), "\n"); strings.TrimSpace(v) != "" && strings.TrimSpace(v) != version {
		return strings.TrimSpace(v)
	}
	return "a newer build"
}

// deckReady is the maren the console comes in as at a quiet moment: a
// prepared tide, or one already on disk (diskTide).
func deckReady() string {
	if v := readyTide(); v != "" {
		return v
	}
	return diskTide()
}

// deckApplyTide swaps the prepared maren in (applyTide) and logs it; when
// another process swapped already, the console only starts again.
func deckApplyTide() error {
	if v := diskTide(); v != "" {
		deckLog("tide: maren on disk is " + v + "; starting again as it")
		return nil
	}
	ver := readyTide()
	deckLog("tide: maren " + ver + " comes in")
	if err := applyTide(); err != nil {
		return err
	}
	deckLog("tide: maren " + ver + " is in; starting again as it")
	return nil
}

// deckTideBusy is why this console may not swap a tide in now ("" = it may):
// one whose console window is gone (an orphan: maren --version fails there,
// 0xc0000142) never swaps; while another console lands a tide, this one waits.
func deckTideBusy() string {
	if !hasConsoleWindow() {
		return "console has no window"
	}
	if pid := landingByOther(); pid != 0 {
		return fmt.Sprintf("another console lands the tide (pid %d)", pid)
	}
	return ""
}

// tideCameIn is how long after a swap the new console tells what came in.
const tideCameIn = 2 * time.Minute

// deckTideNotice is the lines the console shows when it starts right after
// a tide: the new version and what changed (from tide/changed, which the
// swap writes: version, the old version, then the changes).
func deckTideNotice() []string {
	st, err := os.Stat(tideChange())
	if err != nil || time.Since(st.ModTime()) > tideCameIn {
		return nil
	}
	b, err := os.ReadFile(tideChange())
	if err != nil {
		return nil
	}
	return tideNoticeLines(string(b))
}

func tideNoticeLines(note string) []string {
	parts := strings.Split(strings.TrimRight(note, "\n"), "\n")
	if strings.TrimSpace(parts[0]) == "" {
		return nil
	}
	out := []string{"🌱 maren " + strings.TrimSpace(parts[0]) + " is in"}
	n := 0
	for _, l := range parts[min(len(parts), 2):] {
		if l = strings.TrimSpace(l); l != "" && n < 8 {
			out = append(out, "  "+l)
			n++
		}
	}
	return out
}
