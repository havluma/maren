package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/havluma/maren/internal/config"
	"github.com/havluma/vessel"
	"github.com/spf13/cobra"
)

const (
	harborRepo = "harbor"
	harborName = "harbor"
	// globalSkillsRepo holds skills for all work (every session gets them).
	globalSkillsRepo = "_all"
)

// harborDir is the harbor's folder: here, or on its friend (harbor in config.toml, harborPlace).
func harborDir() string {
	_, dir := harborPlace()
	return dir
}

// harborPerson is the name of the person the harbor answers: its [vessel] person
// (vessel.Manifest.PersonName), vessel.DefaultPerson when it is not set, or the harbor lives on
// a friend (its manifest is not read over ssh) or cannot be read.
func harborPerson() string {
	friend, dir := harborPlace()
	if friend != "" {
		return vessel.DefaultPerson
	}
	m, _ := vessel.Read(dir)
	return m.PersonName()
}

// harborPlace is where the harbor lives, from the one setting harbor in config.toml: a folder
// here (unset: <home>/harbor; friend ""), or "<friend>:<path>" on a friend reached by ssh.
func harborPlace() (friend, dir string) {
	g, err := config.LoadGlobal()
	if err != nil || strings.TrimSpace(g.Harbor) == "" {
		return "", filepath.Join(config.Home(), "harbor")
	}
	return splitHarbor(g.Harbor)
}

// splitHarbor reads a harbor setting: "vant:/home/user/.maren/harbor" is on the friend vant;
// "C:/Users/x/.maren/harbor" (a drive letter is one letter) or "/home/x/harbor" is here.
func splitHarbor(s string) (friend, dir string) {
	s = strings.TrimSpace(s)
	if f, p, ok := strings.Cut(s, ":"); ok && len(f) > 1 && !strings.ContainsAny(f, `/\`) {
		return f, p
	}
	return "", filepath.Clean(config.ExpandHome(s))
}

// ensureHarbor makes sure the harbor folder, its memory, vessel.toml and registration exist.
func ensureHarbor() error {
	dir := harborDir()
	if exists(filepath.Join(dir, "vessel.toml")) {
		// repair: its registration may have been removed
		if _, err := config.RepoByName(harborRepo); err != nil {
			if _, err := config.RegisterFolder(harborRepo, dir); err != nil {
				return fmt.Errorf("repairing the harbor: %w", err)
			}
			info("the harbor's registration was missing; restored it")
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Join(dir, "journal"), 0o755); err != nil {
		return err
	}
	mem := filepath.Join(dir, "memory.md")
	if !exists(mem) {
		_ = os.WriteFile(mem, []byte("# Our memory (the user's and the harbor's)\n\n"), 0o644)
	}
	vf := filepath.Join(dir, "vessel.toml")
	if !exists(vf) {
		_ = os.WriteFile(vf, []byte(harborVesselToml), 0o644)
	}
	if _, err := config.RepoByName(harborRepo); err != nil {
		if _, err := config.RegisterFolder(harborRepo, dir); err != nil {
			return err
		}
	}
	return nil
}

var harborCmd = &cobra.Command{
	Use:   "harbor [message...]",
	Short: "Your daily companion: talk about your work, what to do now, what to remember and learn",
	Long: `The harbor is one conversation that stays with you, next to the work
sessions. It knows what maren knows (what needs you, what runs, follow-ups,
issues, notes), keeps a memory and a journal shared by the two of you, and
helps you choose what to do, notice what can be learned, and turn it into
skills every session can use. When it gets too much, tell it.

In the maren console, plain text goes to the harbor; 'harbor' alone opens the
conversation. Its model: [needs] model in ~/.maren/harbor/vessel.toml (an
alias such as opus is the newest of its family). Its memory: ~/.maren/harbor/memory.md.

Where it lives: the harbor setting (a folder here, or friend:path). Its own
vessel ([memory] shared) pulls and pushes its git; maren does not commit to it.

What you said and what it answered is in its voice (voice.log: your words as
[tell from captain → harbor], its answers as [tell from harbor → captain · re: <id>]):
a console that starts shows the last of it.`,
	Example: `  maren harbor "what should I do first today?"
  maren harbor "remember: backend deploys before shop-api"
  maren harbor                      # open the conversation`,
	Args: cobra.ArbitraryArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if harborVoicesOpt {
			return harborVoices()
		}
		friend, _ := harborPlace()
		if friend != "" { // it lives on a friend: only the captain's words go there (vessel over ssh)
			if harborInit || harborCatchup || len(args) == 0 {
				return nil
			}
			return askHarbor(strings.Join(args, " "), oneLineText(os.Getenv(lookingEnv)))
		}
		if err := ensureHarbor(); err != nil {
			return err
		}
		if harborInit {
			return nil // created (the console opens it)
		}
		if harborCatchup {
			return catchUp()
		}
		if len(args) == 0 {
			return errors.New("talk to the harbor in the console or with 'maren harbor <message>'")
		}
		// the console says which island the user looks at (#108)
		looking := oneLineText(os.Getenv(lookingEnv))
		return askHarbor(strings.Join(args, " "), looking)
	},
}

var harborInit, harborCatchup, harborVoicesOpt bool

// catchUpPrompt asks for the once-a-day look at what may have slipped.
const catchUpPrompt = `This is the first time today the user opens maren. Give a short catch-up, at most 4 lines,
warm and plain, no questions back and no lecture:
- what may have been forgotten: work waiting for the user for a while, finished results nobody
  looked at, questions an agent asked, reminders, notes getting old
- follow-ups piling up, and anything that looks worth learning or turning into a skill
- if nothing slipped, say that in one friendly line.
maren shows what the user needs to do (the decide / review / do / fix lines above) before your answer,
itself: do not repeat it; say what
matters most among them, or what slipped that they do not show.
Use the state above and our memory and journal. Do not run commands that change anything.`

// catchUp runs once a day (the console calls it at start): a message to the harbor; its
// answer comes in the console as its own words.
func catchUp() error {
	if g, err := config.LoadGlobal(); err == nil && g.HarborCatchup != nil && !*g.HarborCatchup {
		return nil
	}
	marker := filepath.Join(harborDir(), "last-catchup")
	today := time.Now().Format("2006-01-02")
	if b, err := os.ReadFile(marker); err == nil && strings.TrimSpace(string(b)) == today {
		return nil
	}
	if err := queueRepoVesselTurn(roleHarbor, newsHead+catchUpPrompt); err != nil {
		return err // tried again next time maren opens
	}
	_ = os.WriteFile(marker, []byte(today), 0o644)
	return nil
}

func init() {
	harborCmd.Flags().BoolVar(&harborInit, "init", false, "only create the harbor")
	_ = harborCmd.Flags().MarkHidden("init")
	harborCmd.Flags().BoolVar(&harborVoicesOpt, "voices", false, "the last lines of the harbor's voice and of harbors_also's (read only)")
	harborCmd.Flags().BoolVar(&harborCatchup, "catchup", false, "once a day: what may have slipped (the console runs it at start)")
	rootCmd.AddCommand(harborCmd)
}

// harborBusy reports whether the harbor is answering right now. The
// console's status bar and its work view both ask, each on its own beat:
// an answer younger than harborBusyFor is shared (#257).
func harborBusy() bool {
	harborBusyMu.Lock()
	defer harborBusyMu.Unlock()
	if !harborBusyAt.IsZero() && time.Since(harborBusyAt) < harborBusyFor {
		return harborBusyWas
	}
	harborBusyWas, harborBusyAt = harborBusyNow(), time.Now()
	return harborBusyWas
}

const harborBusyFor = 2500 * time.Millisecond

var (
	harborBusyMu  sync.Mutex
	harborBusyAt  time.Time
	harborBusyWas bool
)

func harborBusyNow() bool {
	return harborInTurn(harborDir())
}

// harborInTurn: the live harbor in dir is in a turn (its state line says
// "turn: ..."); "waits" or anything else is not busy. The console's own
// waits for answers do not count (an old harbor answered without `re: <id>`
// and those waits never ended, so the tide never came: 25 Nov).
func harborInTurn(dir string) bool {
	_, what, _ := strings.Cut(vessel.State(dir), " ")
	return strings.HasPrefix(what, "turn:")
}

// harborWaitsSince is when the live harbor began to wait (its state line "<time> waits");
// zero when it is in a turn or the line says no time.
func harborWaitsSince() time.Time { return waitsSince(vessel.State(harborDir())) }

func waitsSince(state string) time.Time {
	at, what, _ := strings.Cut(state, " ")
	if !strings.HasPrefix(what, "waits") {
		return time.Time{}
	}
	t, _ := time.Parse(time.RFC3339, at)
	return t
}
