package cmd

import (
	"os"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"github.com/havluma/maren/internal/config"
	"github.com/havluma/maren/internal/deck"
)

var lookCmd = &cobra.Command{
	Use:   "look",
	Short: "A sample of each kind of console message, two looks each, to choose from",
	RunE: func(cmd *cobra.Command, args []string) error {
		cols, _, err := term.GetSize(int(os.Stdout.Fd()))
		if err != nil || cols <= 0 {
			cols = 80
		}
		if n, _ := cmd.Flags().GetInt("width"); n > 0 { // the console's width to draw for (piped: 80)
			cols = n
		}
		g, _ := config.LoadGlobal()
		light, _ := cmd.Flags().GetBool("light")
		deck.Look(cmd.OutOrStdout(), cols, light || (g != nil && g.Theme == "light"), harborPerson())
		return nil
	},
}

func init() {
	lookCmd.Flags().Bool("light", false, "the colours for a light terminal")
	lookCmd.Flags().Int("width", 0, "the terminal width to draw for (0: this terminal's)")
	rootCmd.AddCommand(lookCmd)
}
