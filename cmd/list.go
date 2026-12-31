package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/havluma/vessel"
	"github.com/spf13/cobra"

	"github.com/havluma/maren/internal/config"
)

var listOpts struct {
	repo        string
	json, local bool
}

var listCmd = &cobra.Command{
	Use:     "list [text]",
	Aliases: []string{"ls"},
	Short:   "List the vessels and deckhands with their last state line (--json: the same rows as JSON, for the sea mirror)",
	RunE: func(cmd *cobra.Command, args []string) error {
		text := strings.ToLower(strings.Join(args, " "))
		if listOpts.json {
			return listJSON(text)
		}
		vessels := listRows(text)
		if len(vessels) == 0 {
			info("no vessels")
			return nil
		}
		return listVessels(vessels)
	},
}

// listRows are the vessel rows whose name or state line holds text.
func listRows(text string) []vesselRow {
	vessels := []vesselRow{}
	for _, v := range vesselRows() {
		if strings.Contains(strings.ToLower(v.Name+" "+v.State), text) {
			vessels = append(vessels, v)
		}
	}
	return vessels
}

// listJSON prints the rows plain list prints as a JSON array (the vessel's
// sea mirror embeds it as run/mirror/sea-<name>.json on its siblings).
func listJSON(text string) error {
	return json.NewEncoder(os.Stdout).Encode(listRows(text))
}

// listVessels prints the vessels with their last state line.
func listVessels(vs []vesselRow) error {
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "VESSEL\tSTATE\tSAID")
	for _, v := range vs {
		fmt.Fprintf(w, "%s\t%s\t%s\n", v.Name, truncate(v.State, 70), v.At)
	}
	return w.Flush()
}

// ago is how long ago t was, short ("now", "5m", "3h", "2d"; "-" for none).
func ago(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	}
}

// truncate cuts s to n characters on one line.
func truncate(s string, n int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

func init() {
	listCmd.Flags().StringVarP(&listOpts.repo, "repo", "r", "", "with --json: only islands in this repo")
	listCmd.Flags().BoolVar(&listOpts.json, "json", false, "the same rows as a JSON array (what the sea mirror sends)")
	listCmd.Flags().BoolVar(&listOpts.local, "local", false, "with --json: only this machine (skip the friends)")
	_ = listCmd.RegisterFlagCompletionFunc("repo", completeRepos)
	rootCmd.AddCommand(listCmd)
}

func completeRepos(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	repos, _ := config.Repos()
	var out []string
	for _, r := range repos {
		out = append(out, r.Name+"\t"+r.Root)
	}
	return out, cobra.ShellCompDirectiveNoFileComp
}

// vesselRow is a vessel as list shows it: its name, its run/state line
// and when it was written.
type vesselRow struct {
	Name, State, At string
	Work            []workRow `json:",omitempty"` // a deckhand's clones
}

// workRow is a clone under work/: its HEAD, and whether a remote branch has it.
type workRow struct {
	Repo, Sha, Subject string
	Pushed             bool
}

// workRows are the git clones directly under dir/work (unreadable ones skipped).
func workRows(dir string) []workRow {
	var out []workRow
	gits, _ := filepath.Glob(filepath.Join(dir, "work", "*", ".git"))
	for _, g := range gits {
		clone := filepath.Dir(g)
		head, err := exec.Command("git", "-C", clone, "log", "-1", "--format=%h%n%s").Output()
		br, err2 := exec.Command("git", "-C", clone, "branch", "-r", "--contains", "HEAD").Output()
		if err != nil || err2 != nil {
			continue
		}
		sha, subject, _ := strings.Cut(strings.TrimSpace(string(head)), "\n")
		out = append(out, workRow{filepath.Base(clone), sha, truncate(subject, 80), strings.TrimSpace(string(br)) != ""})
	}
	return out
}

// vesselRows are the harbor and every vessel in the sea (deckhands
// included), each with its run/state line ("-" none).
func vesselRows() []vesselRow {
	dirs := []string{harborDir()}
	ents, _ := os.ReadDir(vesselsDir())
	for _, e := range ents {
		if dir := vesselDir(e.Name()); e.IsDir() && dir != "" {
			dirs = append(dirs, dir)
		}
	}
	var out []vesselRow
	for _, dir := range dirs {
		if _, err := vessel.Read(dir); err != nil {
			continue
		}
		r := vesselRow{Name: filepath.Base(dir), State: "-", At: "-"}
		if r.Name == "vessel" {
			r.Name = filepath.Base(filepath.Dir(dir))
		}
		if m, _ := vessel.Read(dir); m.Kind == "deckhand" {
			r.Work = workRows(dir)
		}
		if at, what, ok := strings.Cut(vessel.State(dir), " "); ok {
			r.State, r.At = truncate(what, 300), at // the sea mirror carries it: never huge
			if t, err := time.Parse(time.RFC3339, at); err == nil {
				r.At = ago(t)
			}
		}
		out = append(out, r)
	}
	return out
}
