package cmd

import (
	"cmp"
	"os"
	"strings"

	"github.com/havluma/carrier/msg"
	"github.com/havluma/maren/internal/caller"
	"github.com/havluma/vessel"
	"github.com/spf13/cobra"
)

var sayOpts struct{ file, as, from string }

var sayCmd = &cobra.Command{
	Use:   "say <island> [message...]",
	Short: "Tell a vessel, an island or a deckhand something (the captain's and the harbor's window)",
	Long: `Send a message and return at once. A vessel (a folder in maren's vessels) gets it
in its run/inbox and lives: it answers in a turn of its own, in its voice. An
island's agent gets it at its next turn (never lost because it is busy). A
deckhand (a chore) gets it before its next step; a finished chore says so. A
name set as a remote vessel (maren config set vessel.<name>.url) is posted to
its address; its reply is printed (it waits up to 120 s). Vessels speak to
each other with their own say (vessel say), under the common rule.
--file reads the message from a file (- for standard input), so long text
needs no shell quoting.

--as gives the message a kind, in the one small format vessels share (a head
line "[<kind> from <who>]", then the text): ask, tell, ripple, done or
unsure. To a remote vessel the head line names this harbor as the sender
(its [collective] name, else harbor·<machine>), or the name --from gives; a
text that already has a head line with a sender is posted as it is.

Only the harbor speaks to the captain (its [vessel] person): with its answer
act, in its voice (his console follows it).`,
	Example: `  maren say login-fix "run the tests and fix what fails"
  maren say login-fix --file scope.md`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if p := harborPerson(); caller.IsPerson(args[0]) || strings.EqualFold(args[0], p) {
			return errorf("only the harbor speaks to %s: its answer act (vessel live), in its voice", caller.PersonRef(p))
		}
		text, err := textFrom(args[1:], sayOpts.file)
		kind, ok := vessel.KindOf(sayOpts.as)
		if text = strings.TrimSpace(text); err != nil || text == "" || !ok {
			return cmp.Or(err, errorf("say what? (words or --file; --as one of ask, tell, ripple, done, unsure)"))
		}
		typed := msg.Message{Kind: kind, From: sayFrom(), Text: text}.String()
		if sayOpts.as == "" {
			typed = text
		}
		ref := vesselArg(args[0])
		if base, ok := remoteVessels()[args[0]]; ok {
			return sayToRemote(cmd, args[0], base, text, kind, cmp.Or(sayOpts.from, harborOwnName()))
		}
		switch {
		case vesselDir(ref) != "": // a vessel: a turn of its own
			if os.Getenv("VESSEL_NAME") != "" {
				return errorf("a vessel speaks to vessels with its say tool (vessel say), under the common rule")
			}
			if err := queueRepoVesselTurn(ref, typed); err != nil {
				return err
			}
			info("%s has it: it thinks on its own and answers in its voice (the harbor hears it)", ref)
		default:
			return errorf("no vessel or deckhand %q here (see: maren list)", args[0])
		}
		return nil
	},
}

// wakeBy is who runs maren: you, the harbor, a deckhand, an island's agent.
func wakeBy(getenv func(string) string) string {
	switch o := caller.Origin(getenv); o {
	case "":
		return caller.You // typed in the console
	case caller.Deckhand:
		if c := getenv("MAREN_CHORE"); c != "" {
			return "deckhand " + c
		}
		return o
	default:
		return o
	}
}

// sayFrom is who runs maren say, as a typed message names it.
func sayFrom() string {
	switch by := wakeBy(os.Getenv); by {
	case caller.Harbor:
		return "the harbor"
	case caller.You:
		return caller.PersonRole
	default:
		return by
	}
}

func init() {
	fileFlag(sayCmd, &sayOpts.file)
	sayCmd.Flags().StringVar(&sayOpts.as, "as", "", "the message's kind: ask, tell, ripple, done or unsure (a typed head line)")
	sayCmd.Flags().StringVar(&sayOpts.from, "from", "", "to a remote vessel: the sender its head line names (default: this harbor, harbor·<machine>)")
	rootCmd.AddCommand(sayCmd)
}
