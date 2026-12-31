package cmd

import (
	"bytes"
	"fmt"
	"os"

	"github.com/havluma/maren/internal/name"
	"github.com/spf13/cobra"
)

func init() {
	// Help is said in the current name (see name.Say: paths and refs stay).
	defHelp := rootCmd.HelpFunc()
	rootCmd.SetHelpFunc(func(c *cobra.Command, args []string) {
		var buf bytes.Buffer
		out := c.OutOrStdout()
		// Cobra cannot say whether c has a writer of its own; if it uses its
		// parent's (or stdout), it goes back to that afterwards.
		inherited := out == os.Stdout || (c.HasParent() && c.Parent().OutOrStdout() == out)
		c.SetOut(&buf)
		defHelp(c, args)
		if inherited {
			c.SetOut(nil)
		} else {
			c.SetOut(out)
		}
		fmt.Fprint(out, name.Say(buf.String()))
	})
}
