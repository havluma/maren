package cmd

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

var outboxPeek bool

// outboxCursor is where the highest outbox id read from the remote vessel n is kept.
func outboxCursor(n string) string {
	return filepath.Join(repoVesselRunDir(roleHarbor), "outbox-"+n+".cursor")
}

var outboxCmd = &cobra.Command{
	Use:   "outbox <vessel>",
	Short: "Read what a remote vessel said since the last read",
	Long: `outbox GETs a remote vessel's outbox (<url>/outbox?after=0, its last 200 notes)
with its token, prints the notes newer than the cursor as they are and keeps
the highest id as the new cursor. If the outbox restarted (its highest id is
below the cursor), all its notes are new. --peek prints without moving the cursor.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		n := args[0]
		base, ok := remoteVessels()[n]
		if !ok {
			return errorf("no vessel or deckhand %q here (see: maren list)", n)
		}
		token, err := remoteToken(n)
		if err != nil {
			return err
		}
		ctx := cmd.Context()
		if ctx == nil {
			ctx = context.Background()
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+"/outbox?after=0", nil)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return fmt.Errorf("%s did not answer: %s", n, strings.ReplaceAll(err.Error(), token, "…"))
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		if resp.StatusCode/100 != 2 {
			first, _, _ := strings.Cut(strings.TrimSpace(string(body)), "\n")
			return fmt.Errorf("%s answered %s: %s", n, resp.Status, truncate(first, 300))
		}
		data, _ := os.ReadFile(outboxCursor(n))
		cursor, _ := strconv.Atoi(strings.TrimSpace(string(data)))
		var lines []string
		var ids []int
		top := 0
		for _, l := range strings.Split(string(body), "\n") {
			f, _, _ := strings.Cut(l, " ")
			if id, err := strconv.Atoi(f); err == nil {
				lines, ids, top = append(lines, l), append(ids, id), max(top, id)
			}
		}
		if top < cursor { // the outbox restarted
			cursor = 0
		}
		for i, l := range lines {
			if ids[i] > cursor {
				fmt.Fprintln(cmd.OutOrStdout(), l)
			}
		}
		if outboxPeek || top == cursor || len(lines) == 0 {
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(outboxCursor(n)), 0o755); err != nil {
			return err
		}
		return os.WriteFile(outboxCursor(n), []byte(strconv.Itoa(top)+"\n"), 0o644)
	},
}

func init() {
	outboxCmd.Flags().BoolVar(&outboxPeek, "peek", false, "print without moving the cursor")
	rootCmd.AddCommand(outboxCmd)
}
