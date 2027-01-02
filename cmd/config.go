package cmd

import (
	"fmt"
	"strings"

	"github.com/havluma/maren/internal/config"
	"github.com/spf13/cobra"
)

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Show or change global settings (~/.maren/config.toml) without editing the file",
	Long: `Change simple global settings in ~/.maren/config.toml. The file is created if
needed; its comments and other settings are kept. Agents and templates are
edited in the file itself.

Settings: ` + strings.Join(config.GlobalKeys(), ", ") + `

A vessel that runs elsewhere is a setting too: vessel.<name>.url (maren config set
vessel.lookout.url https://...); its token is the key <name>-token (maren seal set
lookout-token); then 'maren say lookout "..."' posts to it and prints its reply.

A vessel's model is its own vessel.toml's ([needs] model: an id such as
claude-opus-5-6, an alias opus, sonnet or haiku for the newest of the family,
or provider/model with [provider]); none or "default": the oar's default
(the newest Sonnet). maren keeps no roles, harbor_model, agent_driver or
providers any more.`,
	Example: `  maren config set theme light
  maren config get theme`,
}

var configSetCmd = &cobra.Command{
	Use:               "set <key> <value>",
	Short:             "Set a global setting",
	Args:              cobra.MinimumNArgs(2),
	ValidArgsFunction: completeConfigKeys,
	RunE: func(cmd *cobra.Command, args []string) error {
		if ok, err := setRemoteKey(args[0], strings.Join(args[1:], " ")); ok {
			return err
		}
		v, err := config.SetGlobal(args[0], strings.Join(args[1:], " "))
		if err != nil {
			return err
		}
		info("%s = %q in %s", args[0], v, config.GlobalPath())
		return nil
	},
}

var configGetCmd = &cobra.Command{
	Use:               "get [key]",
	Short:             "Show a global setting as set in the file (all when no key)",
	Args:              cobra.MaximumNArgs(1),
	ValidArgsFunction: completeConfigKeys,
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 1 {
			if ok, err := getRemoteKey(args[0]); ok {
				return err
			}
		}
		keys := args
		if len(keys) == 0 {
			keys = config.GlobalKeys()
		}
		shown := false
		for _, k := range keys {
			v, set, err := config.GlobalValue(k)
			if err != nil {
				return err
			}
			switch {
			case len(args) == 1 && set:
				fmt.Println(v)
			case len(args) == 1:
				info("%s is not set (the default applies)", k)
			case set:
				shown = true
				fmt.Printf("%s = %q\n", k, v)
			}
		}
		if len(args) == 0 && !shown {
			info("nothing set in %s (the defaults apply)", config.GlobalPath())
		}
		return nil
	},
}

func completeConfigKeys(cmd *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
	if len(args) > 0 {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	return config.GlobalKeys(), cobra.ShellCompDirectiveNoFileComp
}

func init() {
	configCmd.AddCommand(configSetCmd, configGetCmd)
	rootCmd.AddCommand(configCmd)
}
