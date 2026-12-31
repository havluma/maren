package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"text/tabwriter"

	"github.com/havluma/maren/internal/caller"
	"github.com/havluma/maren/internal/keyring"
	"github.com/havluma/maren/internal/providers"
	"github.com/havluma/oar"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

// The keyring (#139): one place for every credential maren uses, the
// model's key included. Values go in (seal set) and to the tools that need
// them, never out to a screen, a log or a model.

var keyStdin bool

var keyNamesOnly bool

var keyListCmd = &cobra.Command{
	Use:   "keys",
	Short: "The keys' names and where they are kept (never their values)",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		ks, err := keyring.List()
		if err != nil {
			return err
		}
		if keyNamesOnly {
			for _, k := range ks {
				fmt.Println(k.Name)
			}
			return nil
		}
		if len(ks) == 0 {
			info("the keyring is empty (%s). Add one with: maren seal set anthropic", keyring.Where())
			return nil
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "KEY\tKEPT IN")
		for _, k := range ks {
			fmt.Fprintf(w, "%s\t%s\n", k.Name, k.Where)
		}
		return w.Flush()
	},
}

var keySetCmd = &cobra.Command{
	Use:   "set <name>",
	Short: "Keep a key in the keyring (a model key, an environment's credential): asks for its value without showing it (--stdin reads it from a pipe)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := keyring.ValidName(args[0]); err != nil {
			return err
		}
		if !keyByUser() {
			return errors.New("refused: only you keep keys, in your own terminal (an agent never handles a key's value)")
		}
		v, err := readKeyValue(args[0])
		if err != nil {
			return err
		}
		where, err := keyring.Set(args[0], v)
		if err != nil {
			return err
		}
		info("%s is kept in the %s", args[0], where)
		return nil
	},
}

var keyRmCmd = &cobra.Command{
	Use:     "rm <name>",
	Aliases: []string{"remove", "delete"},
	Short:   "Remove a key from the keyring",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if !keyByUser() {
			return errors.New("refused: only you remove keys")
		}
		ok, err := keyring.Delete(args[0])
		if err != nil {
			return err
		}
		if !ok {
			info("there was no key %s", args[0])
			return nil
		}
		info("%s is removed", args[0])
		return nil
	},
}

var keyRunEnv string

var keyRunCmd = &cobra.Command{
	Use:   "run <name> --env <VAR> -- <command> [args...]",
	Short: "Run a command with a keyring key in its environment (the value is never shown)",
	Args:  cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		if cmd.ArgsLenAtDash() != 1 {
			return errors.New("usage: maren seal run <name> --env <VAR> -- <command> [args...]")
		}
		code, err := runWithKey(args[0], keyRunEnv, args[1:])
		if err != nil {
			return err
		}
		if code != 0 {
			os.Exit(code)
		}
		return nil
	},
}

// runWithKey runs argv with env=<key name's value> added to its environment,
// stdin/stdout/stderr passed through, and returns its exit code. The value
// goes only into the child's environment: never printed, logged or put in an error.
func runWithKey(name, env string, argv []string) (int, error) {
	if env == "" || strings.Contains(env, "=") {
		return 0, errors.New("--env <VAR> names the environment variable that gets the key")
	}
	v, err := keyring.Get(name)
	if errors.Is(err, keyring.ErrNotFound) {
		return 0, fmt.Errorf("there is no key %s in the keyring: maren seal set %s (in your own terminal)", name, name)
	}
	if err != nil {
		return 0, err
	}
	c := exec.Command(argv[0], argv[1:]...)
	c.Env = append(os.Environ(), env+"="+v)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := c.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return ee.ExitCode(), nil
		}
		return 0, fmt.Errorf("could not run %s: %w", argv[0], err)
	}
	return 0, nil
}

// keyByUser: the captain himself, not an agent, a deckhand, the console or the
// server (those never handle a key's value).
func keyByUser() bool { return callerOrigin() == caller.You }

// readKeyValue asks for the value without echo, or reads it from stdin
// (--stdin: one line, or all of it for a multi-line key).
func readKeyValue(name string) (string, error) {
	if keyStdin {
		b, err := io.ReadAll(io.LimitReader(os.Stdin, 64<<10))
		if err != nil {
			return "", err
		}
		v := strings.TrimRight(string(b), "\r\n")
		if v == "" {
			return "", errors.New("nothing came on stdin")
		}
		return v, nil
	}
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		return "", errors.New("no terminal to ask in: pipe the value with --stdin")
	}
	fmt.Fprintf(os.Stderr, "%s (not shown): ", name)
	b, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", fmt.Errorf("could not ask without showing it (%v): pipe the value with --stdin", err)
	}
	v := strings.TrimRight(string(b), "\r\n")
	if v == "" {
		return "", errors.New("no value given: nothing kept")
	}
	return v, nil
}

func init() {
	keyListCmd.Flags().BoolVar(&keyNamesOnly, "names", false, "names only, one per line")
	keySetCmd.Flags().BoolVar(&keyStdin, "stdin", false, "read the value from stdin (a pipe) instead of asking")
	keyRunCmd.Flags().StringVar(&keyRunEnv, "env", "", "the environment variable that gets the key's value")
	sealCmd.AddCommand(keyListCmd, keySetCmd, keyRmCmd, keyRunCmd)
}

// neededKeys are the keyring names a machine needs: "anthropic" (the oar).
func neededKeys(machine string) []string {
	return []string{providers.AnthropicKeyring}
}

// missingKeys are the needed names that have is without.
func missingKeys(needed, has []string) []string {
	got := map[string]bool{}
	for _, k := range has {
		got[k] = true
	}
	var out []string
	for _, k := range needed {
		if !got[k] {
			out = append(out, k)
		}
	}
	return out
}

// noAnthropic says that a machine has no way in to Anthropic for the oar:
// the roles on the oar there cannot start, and nothing takes their turns
// (#166, #171). It is said, never left silent.
const noAnthropic = "no anthropic key or login: the roles on the oar cannot start here, and nothing else takes their turns (maren seal set anthropic, or maren oar login)"

// oarOtherwise says whether the oar has a way in on this machine besides
// the keyring's key: its Claude subscription login or ANTHROPIC_API_KEY.
func oarOtherwise() bool {
	return os.Getenv(providers.AnthropicEnv) != "" || !oar.LoginExpires(providers.AuthFile()).IsZero()
}

// keyLines are what a machine lacks, one line each: the oar's key first,
// plainly, then the environments' keys by name. The oar's key counts as
// there when the oar has another way in (otherwise: its subscription
// login or ANTHROPIC_API_KEY).
func keyLines(needed, has []string, otherwise bool) []string {
	var out []string
	var others []string
	for _, k := range missingKeys(needed, has) {
		if k == providers.AnthropicKeyring {
			if !otherwise {
				out = append(out, say(noAnthropic))
			}
			continue
		}
		others = append(others, k)
	}
	if len(others) > 0 {
		out = append(out, say("keys missing: "+strings.Join(others, ", ")+" (maren seal set <name>)"))
	}
	return out
}
