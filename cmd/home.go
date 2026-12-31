package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/havluma/maren/internal/portable"
	"github.com/spf13/cobra"
)

// maren home: what of this home would be lost if the machine died now, and
// the steps to bring a fresh machine to it (docs/one-home.md). Both only read.

var homeOpts struct {
	home   string
	all    bool
	asJSON bool
	dryRun bool
}

var homeCmd = &cobra.Command{
	Use:   "home",
	Short: "One home on any machine: what would be lost here, and how a new machine is brought up",
}

var homeCheckCmd = &cobra.Command{
	Use:   "check",
	Short: "What on this machine would be lost if it died now (exit 1 when something would)",
	Long: `Lists what of the home would be lost if this machine died now, what must be set
up again on a new machine, and (--all) what is safe. Only reads; never prints a
file's content. Exits 1 while anything would be lost.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		lost, err := homeCheck(os.Stdout, homeOpts.home, homeOpts.all, homeOpts.asJSON)
		if err != nil {
			return err
		}
		if lost > 0 {
			os.Exit(1) // the report says what
		}
		return nil
	},
}

var homeBootstrapCmd = &cobra.Command{
	Use:   "bootstrap --dry-run",
	Short: "The steps to bring a fresh Windows machine to this home (only a plan: nothing runs)",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return homeBootstrap(os.Stdout, homeOpts.home, homeOpts.dryRun, homeOpts.asJSON)
	},
}

func init() {
	for _, c := range []*cobra.Command{homeCheckCmd, homeBootstrapCmd} {
		c.Flags().StringVar(&homeOpts.home, "home", "", "the home to look at (default: this maren's home)")
		c.Flags().BoolVar(&homeOpts.asJSON, "json", false, "print JSON")
		homeCmd.AddCommand(c)
	}
	homeCheckCmd.Flags().BoolVar(&homeOpts.all, "all", false, "also show what is safe")
	homeBootstrapCmd.Flags().BoolVar(&homeOpts.dryRun, "dry-run", false, "print the plan (the only mode yet)")
	rootCmd.AddCommand(homeCmd)
}

func homeReport(home string) (*portable.Report, error) {
	if home == "" {
		h, err := portable.Home()
		if err != nil {
			return nil, err
		}
		home = h
	}
	vh := os.Getenv("VESSEL_HOME") // an older vessel home (waits, currents), if one is left here
	if vh == "" {
		if u, err := os.UserHomeDir(); err == nil {
			vh = filepath.Join(u, ".vessel")
		}
	}
	return portable.Check(portable.Options{Home: home, VesselHome: vh})
}

func homeJSON(w io.Writer, v any) error {
	e := json.NewEncoder(w)
	e.SetIndent("", "  ")
	return e.Encode(v)
}

// homeCheck prints the check and returns how many things would be lost.
func homeCheck(w io.Writer, home string, all, asJSON bool) (int, error) {
	r, err := homeReport(home)
	if err != nil {
		return 0, err
	}
	lost := len(r.Lost())
	if asJSON {
		return lost, homeJSON(w, r)
	}
	fmt.Fprintf(w, "home:    %s\n", r.Home)
	if len(r.Friends) == 0 {
		fmt.Fprintln(w, "friends: none")
	} else {
		fmt.Fprintf(w, "friends: %s\n", strings.Join(r.Friends, ", "))
	}
	section := func(title string, l portable.Level) {
		var lines []string
		for _, f := range r.Findings {
			if f.Level == l {
				line := "  " + f.Say
				if f.Holds != "" {
					line += "  [" + string(f.Holds) + "]"
				}
				lines = append(lines, line)
			}
		}
		if len(lines) == 0 {
			return
		}
		fmt.Fprintf(w, "\n%s (%d):\n%s\n", title, len(lines), strings.Join(lines, "\n"))
	}
	section("would be lost if this machine died now", portable.Lost)
	section("set up again on a new machine", portable.Again)
	if all {
		section("safe", portable.Safe)
	}
	if lost == 0 {
		fmt.Fprintln(w, "\nnothing would be lost")
	}
	return lost, nil
}

func homeBootstrap(w io.Writer, home string, dry, asJSON bool) error {
	if !dry {
		return errors.New("only the plan exists yet: say --dry-run")
	}
	r, err := homeReport(home)
	if err != nil {
		return err
	}
	steps := portable.Plan(r)
	if asJSON {
		return homeJSON(w, steps)
	}
	fmt.Fprintln(w, "dry run: the steps to bring a fresh Windows machine to this home (nothing runs)")
	for i, s := range steps {
		mark := " "
		if s.Done {
			mark = "x"
		}
		fmt.Fprintf(w, "\n%d. [%s] %s\n", i+1, mark, s.Title)
		if s.Why != "" {
			fmt.Fprintf(w, "   %s\n", s.Why)
		}
		for _, c := range s.Commands {
			fmt.Fprintf(w, "     %s\n", c)
		}
	}
	if n := len(r.Lost()); n > 0 {
		fmt.Fprintf(w, "\n%d thing(s) here would not reach the new machine: see maren home check\n", n)
	}
	return nil
}
