package cmd

import (
	"github.com/spf13/cobra"
)

var consoleCmd = &cobra.Command{
	Use:     "console",
	Aliases: []string{"c"},
	Short:   "The console: the harbor's talk and what needs you (also: maren)",
	Long: `The console is the harbor's talk and an input box: what you type goes to the
harbor, and what needs you is shown in the talk. A new maren (the tide) comes
in at a quiet moment and the console starts again as it.`,
	RunE: func(cmd *cobra.Command, args []string) error { return runDeck() },
}

func init() { rootCmd.AddCommand(consoleCmd) }
