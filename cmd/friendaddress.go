package cmd

// A friend's ssh addresses, tried in order (e.g. its LAN address, then its
// Tailscale name). See internal/hosts/route.go.

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/havluma/maren/internal/hosts"
	"github.com/spf13/cobra"
)

var friendAddressFirst bool

var friendAddressCmd = &cobra.Command{
	Use:     "address <name> [list | add <user@host> | rm <user@host>]",
	Aliases: []string{"addresses", "addr"},
	Short:   "A friend's ssh addresses, tried in order (e.g. LAN first, then Tailscale)",
	Long: `An ssh friend can have several addresses. They are tried in order with a short
connect timeout; the first that answers is used, and remembered for a few minutes
so calls do not wait for a dead one. A friend with one address works as always.

The first address stays 'target' in hosts.toml (older marens use only that one);
the others are kept under 'also'.`,
	Example: `  maren friend address vant                          # list them, and which is in use
  maren friend address vant add user@vant            # tried after the others (e.g. Tailscale)
  maren friend address vant add user@192.168.1.20 --first
  maren friend address vant rm user@192.168.1.20`,
	Args: cobra.RangeArgs(1, 3),
	RunE: func(cmd *cobra.Command, args []string) error {
		hs, err := hosts.Load()
		if err != nil {
			return err
		}
		h := hs[args[0]]
		if h == nil {
			return errorf("no friend %q (maren friend)", args[0])
		}
		if h.Type != "ssh" {
			return fmt.Errorf("%s is a %s friend; addresses are for ssh friends", h.Name, h.Type)
		}
		verb := "list"
		if len(args) > 1 {
			verb = args[1]
		}
		addrs := h.Addresses()
		switch verb {
		case "list", "ls":
			if len(args) > 2 {
				return errors.New("list takes no address")
			}
			return listAddresses(h)
		case "add":
			if len(args) != 3 {
				return errors.New("give the address: maren friend address " + h.Name + " add <user@host>")
			}
			a := strings.TrimSpace(args[2])
			if err := hosts.ValidAddress(a); err != nil {
				return err
			}
			addrs = removeString(addrs, a)
			if friendAddressFirst {
				addrs = append([]string{a}, addrs...)
			} else {
				addrs = append(addrs, a)
			}
		case "rm", "remove":
			if len(args) != 3 {
				return errors.New("give the address: maren friend address " + h.Name + " rm <user@host>")
			}
			left := removeString(addrs, strings.TrimSpace(args[2]))
			if len(left) == len(addrs) {
				return fmt.Errorf("%s has no address %q (maren friend address %s)", h.Name, args[2], h.Name)
			}
			if len(left) == 0 {
				return errorf("that is %s's only address; forget the friend instead: maren friend rm %s", h.Name, h.Name)
			}
			addrs = left
		default:
			return fmt.Errorf("unknown %q: use list, add or rm", verb)
		}
		h.SetAddresses(addrs)
		if err := hosts.Save(hs); err != nil {
			return err
		}
		hosts.ForgetRoute(h.Name)
		if verb == "add" {
			info("added; if ssh does not know this address yet, ssh to it once by hand")
		}
		return listAddresses(h)
	},
}

func listAddresses(h *hosts.Host) error {
	addrs := h.Addresses()
	use, known := "", false
	if len(addrs) > 1 {
		h.Route() // tries them, unless one is remembered
		use, known = h.Remembered()
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	head := h.Name + ": tried in order"
	if len(addrs) > 1 && !known {
		head += " (none answers now)"
	}
	fmt.Fprintln(w, head)
	for i, a := range addrs {
		mark := ""
		if known && a == use {
			mark = "in use"
		}
		fmt.Fprintf(w, "  %d. %s\t%s\t%s\n", i+1, a, hosts.NetworkOf(a), mark)
	}
	return w.Flush()
}

func removeString(list []string, s string) []string {
	var out []string
	for _, x := range list {
		if x != s {
			out = append(out, x)
		}
	}
	return out
}

func init() {
	friendAddressCmd.Flags().BoolVar(&friendAddressFirst, "first", false, "with add: try this address before the others")
	hostCmd.AddCommand(friendAddressCmd)
}
