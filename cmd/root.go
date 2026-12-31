// Package cmd implements the maren command line.
package cmd

import (
	"fmt"
	"os"
	"runtime/debug"

	"github.com/havluma/maren/internal/caller"
	"github.com/havluma/maren/internal/name"
	"github.com/havluma/maren/internal/proc"
	"github.com/spf13/cobra"
)

var version = "dev"

var rootCmd = &cobra.Command{
	Use:   name.Binary,
	Short: "Control parallel AI coding-agent sessions across git repos and worktrees",
	Long: `maren is the sea: it runs vessels (the harbor, repo vessels, work vessels,
deckhands) on the oar, each in its own folder, worktree and branch.

Three verbs:
  maren                    the console: talk to the harbor, see the sea
  maren say <vessel> "…"   tell a vessel something
  maren list               every vessel at work

The rest (tide, friend, seal, config, repo, home, ...) is the sea's own
mechanics.`,
	Version:           version,
	CompletionOptions: cobra.CompletionOptions{DisableDefaultCmd: true},
	SilenceUsage:      true,
	SilenceErrors:     true, // Execute prints them, in the current name
}

func init() {
	// A build without a version stamp (a plain go build) still says which
	// commit it came from.
	if version == "dev" {
		if bi, ok := debug.ReadBuildInfo(); ok {
			rev, dirty := "", false
			for _, s := range bi.Settings {
				switch s.Key {
				case "vcs.revision":
					rev = s.Value
				case "vcs.modified":
					dirty = s.Value == "true"
				}
			}
			if len(rev) >= 7 {
				version = "dev-" + rev[:7]
				if dirty {
					version += "-dirty"
				}
			}
		}
		rootCmd.Version = version
	}
	// Set here (not in the literal) to avoid an initialization cycle with runUI.
	rootCmd.RunE = func(cmd *cobra.Command, args []string) error {
		if isTerminal() && os.Getenv("MAREN_TUI") == "" {
			return runDeck()
		}
		if err := listCmd.RunE(listCmd, nil); err != nil {
			return err
		}
		info("\nType 'maren help' for commands, 'maren help <command>' for details.")
		return nil
	}
}

// Execute runs the CLI.
func Execute() {
	readOrigin()
	// Everything maren starts from here on is maren's own call, not the captain's.
	_ = os.Setenv(caller.Internal, "1")
	if code, handled := forward(os.Args[1:]); handled {
		os.Exit(code)
	}
	proc.AddUserPaths() // find the agent in ~/.pi/agent/bin etc. without the user's shell setup
	if err := rootCmd.Execute(); err != nil {
		// Errors from deeper down ("see: maren list") are said in the current
		// name like help; quoted values, paths and refs stay (name.Say).
		fmt.Fprintln(os.Stderr, "Error:", say(err.Error()))
		os.Exit(1)
	}
}

// launchOrigin is who started this maren, read before Execute marks
// everything after it as maren's own call (caller.Internal).
var (
	launchOrigin    string
	launchOriginSet bool
)

// readOrigin notes who started this maren (caller.Origin).
func readOrigin() { launchOrigin, launchOriginSet = caller.Origin(os.Getenv), true }

// callerOrigin is who runs this command (caller.Origin): the captain (You) in his
// own terminal, an agent, a deckhand, the console, the server.
func callerOrigin() string {
	if launchOriginSet {
		return launchOrigin
	}
	return caller.Origin(os.Getenv) // not started through Execute (tests)
}
