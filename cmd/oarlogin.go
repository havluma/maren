package cmd

import (
	"fmt"
	"os"
	"time"

	"github.com/havluma/maren/internal/proc"
	"github.com/havluma/maren/internal/providers"
	"github.com/havluma/oar"
	"github.com/spf13/cobra"
)

var oarCmd = &cobra.Command{
	Use:   "oar",
	Short: "The oar: its own Claude subscription login (log in, log out, status)",
	Long: `The oar is maren's own agent.

The oar can use your Claude subscription (Claude Pro/Max): you approve it in
your browser and the oar keeps the login itself, in OAR_AUTH_FILE, else
oar/auth.json in your config folder (%AppData% on Windows, ~/.config
elsewhere), readable by you only. Its token is refreshed by itself. With a
login there it comes first for the anthropic provider, before the keyring's
key and ANTHROPIC_API_KEY.

This is against Anthropic's terms for Claude Code (docs/oar.md, "Claude
accounts"): the account is yours and so is the choice.

  maren oar login              sign in with your Claude Pro/Max subscription
  maren oar login --manual     no browser here: paste the code Anthropic shows
  maren oar status             which login the oar uses`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return cmd.Help()
	},
}

var oarLoginManual bool

var oarLoginCmd = &cobra.Command{
	Use:   "login",
	Short: "Sign the oar in to your Claude subscription (in the browser)",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		err := oar.Login(cmd.Context(), oar.LoginOptions{Path: providers.AuthFile(),
			Out: os.Stderr, In: os.Stdin, Manual: oarLoginManual,
			Open: func(u string) error { return proc.OpenURL(u) },
		})
		if err != nil {
			return err
		}
		info("the oar is signed in with your Claude subscription (%s)", providers.AuthFile())
		return nil
	},
}

var oarStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Which Anthropic login the oar uses",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if exp := oar.LoginExpires(providers.AuthFile()); !exp.IsZero() {
			fmt.Printf("%s, in %s (token until %s, refreshed by itself)\n", providers.LoginLabel, providers.AuthFile(), exp.Format(time.DateTime))
			return nil
		}
		if cred := providers.AnthropicCredential(); cred != "" {
			fmt.Println(cred)
			return nil
		}
		fmt.Println(say("no login: the oar cannot use Anthropic (maren oar login, or an API key)"))
		return nil
	},
}

func init() {
	oarLoginCmd.Flags().BoolVar(&oarLoginManual, "manual", false, "no browser here: sign in anywhere and paste the code Anthropic shows")
	oarCmd.AddCommand(oarLoginCmd, oarStatusCmd)
	rootCmd.AddCommand(oarCmd)
}
