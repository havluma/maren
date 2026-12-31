package cmd

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/havluma/maren/internal/hosts"
	"github.com/havluma/maren/internal/name"
	"github.com/spf13/cobra"
)

var hostCmd = &cobra.Command{
	Use:     "friend",
	Aliases: []string{"host", "friends"},
	Short:   "Friends: other machines running maren (WSL, SSH), open water next to our sea",
	Long: `A friend is open water next to our sea: another machine running maren, part
of us, that maren protects and cares for.

  wsl   a WSL distribution, from Windows (wsl.exe)
  ssh   any machine reachable with ssh, e.g. over a WireGuard network

'maren list' and the console show sessions from all friends. Refer to a session
there as friend:session (e.g. wsl:api/login-fix), or add --friend <name> (or
--host <name>) to any command to run it there:

  maren list --friend wsl
  maren say wsl:login-fix "..."

Install maren on a friend with 'maren friend setup <name>' (downloads the release
into ~/.local/bin there).

An ssh friend can have several addresses, tried in order (e.g. LAN first, then
Tailscale): give --ssh more than once, or see 'maren friend address'.

'maren friend' shows how each friend is (there or silent, its maren, disk, load)
and what maren did for it lately. While the harbor lives, maren looks after
its friends every half hour: one that was away catches up with the maren it
should run, sessions there whose PR has merged are washed away like ours, and a
friend that is low on disk or busy gets no heavy work. 

Friends can carry new islands: with island_place = auto (maren config set),
a new island places itself on a friend that is well and ready for the repo
else it stays home. 'maren friend
unsafe <name>' keeps a friend out; 'maren friend allow <name> --env dev' lets
that environment's own files go along (never one marked confirm, like prod).`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error { return showFriends() },
}

var hostAddOpts struct {
	wsl, maren string
	ssh                    []string
	port                   int
}

var hostAddCmd = &cobra.Command{
	Use:   "add [name] (--wsl <distro> | --ssh <user@host> [--ssh <user@host>...])",
	Short: "Add a friend: a WSL distribution or an SSH host",
	Example: `  maren friend add --wsl Ubuntu                     # named "wsl"
  maren friend add wsl --wsl Ubuntu
  maren friend add box --ssh user@10.0.0.2          # e.g. a WireGuard address
  maren friend add vant --ssh user@192.168.1.20 --ssh user@vant   # LAN first, then Tailscale
  maren friend add box --ssh box --maren /usr/local/bin/maren`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		hostAddOpts.wsl = hosts.CleanDistro(hostAddOpts.wsl)
		if hostAddOpts.wsl != "" {
			if known := hosts.WSLDistros(); len(known) > 0 && !containsFold(known, hostAddOpts.wsl) {
				return fmt.Errorf("no WSL distribution %q; installed: %s", hostAddOpts.wsl, strings.Join(known, ", "))
			}
		}
		name := ""
		if len(args) > 0 {
			name = args[0]
		}
		if name == "" {
			switch {
			case hostAddOpts.wsl != "":
				name = "wsl"
			case len(hostAddOpts.ssh) > 0:
				t := hostAddOpts.ssh[0]
				if i := strings.LastIndex(t, "@"); i >= 0 {
					t = t[i+1:]
				}
				name = strings.NewReplacer(".", "-", ":", "-").Replace(t)
			default:
				return errors.New("give --wsl <distro> or --ssh <user@host>")
			}
		}
		if err := hosts.ValidName(name); err != nil {
			return err
		}
		h := &hosts.Host{Name: name, MarenPath: hostAddOpts.maren, Port: hostAddOpts.port}
		switch {
		case hostAddOpts.wsl != "" && len(hostAddOpts.ssh) > 0:
			return errors.New("use either --wsl or --ssh")
		case hostAddOpts.wsl != "":
			h.Type, h.Distro = "wsl", hostAddOpts.wsl
		case len(hostAddOpts.ssh) > 0:
			for _, a := range hostAddOpts.ssh {
				if err := hosts.ValidAddress(strings.TrimSpace(a)); err != nil {
					return err
				}
			}
			h.Type = "ssh"
			h.SetAddresses(hostAddOpts.ssh)
		default:
			return errors.New("give --wsl <distro> or --ssh <user@host>")
		}
		hs, err := hosts.Load()
		if err != nil {
			return err
		}
		hs[name] = h
		if err := hosts.Save(hs); err != nil {
			return err
		}
		info("added friend %s (%s)", name, h.Describe())
		if v, err := hostVersion(h); err == nil {
			info("maren on %s: %s", name, v)
		} else {
			info("maren is not reachable on %s yet: run 'maren friend setup %s' to install it", name, name)
		}
		return nil
	},
}

func hostVersion(h *hosts.Host) (string, error) {
	c, err := h.MarenCmd([]string{"--version"}, false)
	if err != nil {
		return "", err
	}
	done := make(chan struct{})
	var out []byte
	var stderr strings.Builder
	c.Stderr = &stderr
	go func() { out, err = c.Output(); close(done) }()
	select {
	case <-done:
	case <-time.After(15 * time.Second):
		if c.Process != nil {
			_ = c.Process.Kill()
		}
		return "", errors.New("timed out")
	}
	if err != nil {
		return "", hostProblem(h, stderr.String(), err)
	}
	return strings.TrimSpace(strings.ReplaceAll(string(out), "\x00", "")), nil
}

var hostListCmd = &cobra.Command{
	Use:     "list",
	Aliases: []string{"ls"},
	Short:   "Show each friend: how it is, its maren, and what maren did for it lately",
	Args:    cobra.NoArgs,
	RunE:    func(cmd *cobra.Command, args []string) error { return showFriends() },
}

var hostRmCmd = &cobra.Command{
	Use:   "rm <name>",
	Short: "Forget a friend (nothing is changed there)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		hs, err := hosts.Load()
		if err != nil {
			return err
		}
		if _, ok := hs[args[0]]; !ok {
			return fmt.Errorf("no friend %q", args[0])
		}
		delete(hs, args[0])
		hosts.UpdateCare(func(c map[string]*hosts.Friend) { delete(c, args[0]) })
		hosts.ForgetRoute(args[0])
		return hosts.Save(hs)
	},
}

var hostSetupOpts struct{ version, binary string }

var hostSetupCmd = &cobra.Command{
	Use:   "setup <name>",
	Short: "Install or update maren on a friend (into ~/.local/bin)",
	Long: `Install maren on a friend into ~/.local/bin/maren.

The release matching the friend's OS and CPU is downloaded here with the GitHub
CLI and copied there (WSL: shared filesystem, SSH: scp). If gh cannot download it, the friend downloads it itself with curl.
Use --binary to copy a specific build instead (e.g. GOOS=linux go build).`,
	Example: `  maren friend setup wsl
  maren friend setup box --version v0.2.0
  maren friend setup wsl --binary ./maren-linux`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		hs, err := hosts.Load()
		if err != nil {
			return err
		}
		h, ok := hs[args[0]]
		if !ok {
			return errorf("no friend %q (maren friend add)", args[0])
		}
		bin := hostSetupOpts.binary
		if bin == "" {
			goos, goarch, err := hostPlatform(h)
			if err != nil {
				return err
			}
			v := hostSetupOpts.version
			if v == "" && !strings.Contains(version, "dev") {
				v = "v" + strings.TrimPrefix(version, "v")
			}
			info("friend %s is %s/%s; downloading maren %s...", h.Name, goos, goarch, orLatest(v))
			dir, err := os.MkdirTemp("", "maren-setup")
			if err != nil {
				return err
			}
			defer os.RemoveAll(dir)
			if bin, err = downloadRelease(v, goos, goarch, dir); err != nil {
				info("gh download failed (%v); letting the friend download it", err)
				return hostCurlInstall(h, v)
			}
		}
		if err := pushBinary(h, bin); err != nil {
			return err
		}
		v, err := hostVersion(h)
		if err != nil {
			return errorf("installed, but maren does not run on %s: %w", h.Name, err)
		}
		hosts.UpdateCare(func(c map[string]*hosts.Friend) {
			f := lookedAt(c, h.Name, probeFriend(h), time.Now())
			f.Note(time.Now(), "set up maren "+hosts.VersionOf(v))
		})
		info("%s: %s installed in ~/.local/bin/maren", h.Name, v)
		return checkHost(h)
	},
}

// hostTools are the programs maren uses on a friend; maren itself only needs
// git, the rest depends on what you do there.
var hostTools = []struct{ name, why, hint string }{
	{"git", "worktrees and branches", "sudo apt install git"},
	{"claude", "Claude Code (optional: islands on claude-code:<model>)", "https://claude.com/claude-code, then 'claude login' there"},
	{"node", "runs Claude Code", "https://nodejs.org (or nvm)"},
	{"gh", "GitHub issues and PRs", "https://cli.github.com, then gh auth login"},
}

// checkHost runs 'command -v' for each tool on the host (one round trip).
func checkHost(h *hosts.Host) error {
	var script strings.Builder
	script.WriteString("for t in maren")
	for _, t := range hostTools {
		script.WriteString(" " + t.name)
	}
	script.WriteString(`; do p=$(command -v $t 2>/dev/null); [ $t = maren ] && [ -z "$p" ] && [ -x ~/.local/bin/maren ] && p=~/.local/bin/maren; echo "$t=$p"; done`)
	c, err := h.Script(script.String(), false)
	if err != nil {
		return err
	}
	out, err := c.Output()
	if err != nil {
		return fmt.Errorf("cannot reach %s: %w", h.Name, err)
	}
	found := map[string]string{}
	for _, line := range strings.Split(strings.ReplaceAll(string(out), "\x00", ""), "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok {
			found[k] = v
		}
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintf(w, "TOOL\tON %s\tUSED FOR\n", strings.ToUpper(h.Name))
	status := func(name string) string {
		p := found[name]
		if p == "" {
			return "missing"
		}
		if strings.HasPrefix(p, "/mnt/") {
			return "windows only (" + p + ")"
		}
		return "ok"
	}
	fmt.Fprintf(w, "maren\t%s\tthis tool\n", status("maren"))
	var missing []string
	for _, t := range hostTools {
		st := status(t.name)
		fmt.Fprintf(w, "%s\t%s\t%s\n", t.name, st, t.why)
		if st != "ok" {
			missing = append(missing, "  "+t.name+": "+t.hint)
		}
	}
	_ = w.Flush()
	if len(missing) > 0 {
		info("\nto install on %s:\n%s", h.Name, strings.Join(missing, "\n"))
	}
	return nil
}

func orLatest(v string) string {
	if v == "" {
		return "(latest)"
	}
	return v
}

// hostPlatform returns the host's GOOS/GOARCH from uname.
func hostPlatform(h *hosts.Host) (string, string, error) {
	c, err := h.Script("uname -sm", false)
	if err != nil {
		return "", "", err
	}
	out, err := c.Output()
	if err != nil {
		return "", "", fmt.Errorf("cannot reach %s: %w", h.Name, err)
	}
	f := strings.Fields(strings.ToLower(strings.ReplaceAll(string(out), "\x00", "")))
	if len(f) < 2 {
		return "", "", fmt.Errorf("unexpected uname output %q", out)
	}
	arch := map[string]string{"x86_64": "amd64", "amd64": "amd64", "aarch64": "arm64", "arm64": "arm64"}[f[1]]
	if arch == "" {
		return "", "", fmt.Errorf("unsupported CPU %s", f[1])
	}
	return f[0], arch, nil
}

// downloadRelease fetches the release archive with gh and extracts the
// binary: maren_...
func downloadRelease(tag, goos, goarch, dir string) (string, error) {
	n := name.Binary
	args := []string{"release", "download"}
	if tag != "" {
		args = append(args, tag)
	}
	args = append(args, "--repo", hosts.Repo, "--pattern", n+"_*_"+goos+"_"+goarch+".tar.gz", "--dir", dir)
	if out, err := exec.Command("gh", args...).CombinedOutput(); err != nil {
		return "", fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	matches, _ := filepath.Glob(filepath.Join(dir, n+"_*.tar.gz"))
	if len(matches) == 0 {
		return "", errors.New("no archive downloaded")
	}
	return extractMaren(matches[0], dir)
}

func extractMaren(archive, dir string) (string, error) {
	f, err := os.Open(archive)
	if err != nil {
		return "", err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return "", err
	}
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err != nil {
			return "", fmt.Errorf("no %s in %s", name.Binary, archive)
		}
		if b := filepath.Base(hdr.Name); b == name.Binary {
			out := filepath.Join(dir, b)
			w, err := os.Create(out)
			if err != nil {
				return "", err
			}
			_, err = io.Copy(w, tr)
			w.Close()
			return out, err
		}
	}
}

// pushBinary copies a local binary to ~/.local/bin/maren on the host.
func pushBinary(h *hosts.Host, bin string) error {
	abs, err := filepath.Abs(bin)
	if err != nil {
		return err
	}
	switch h.Type {
	case "wsl":
		script := "mkdir -p ~/.local/bin && cp \"$(wslpath " + hosts.Quote(abs) + ")\" ~/.local/bin/maren.new && chmod +x ~/.local/bin/maren.new && mv -f ~/.local/bin/maren.new ~/.local/bin/maren"
		c, err := h.Script(script, false)
		if err != nil {
			return err
		}
		if out, err := c.CombinedOutput(); err != nil {
			leaveNothing(h)
			return fmt.Errorf("copy to %s failed: %v %s", h.Name, err, strings.ReplaceAll(string(out), "\x00", ""))
		}
		return nil
	case "ssh":
		c, err := h.Script("mkdir -p ~/.local/bin", false)
		if err != nil {
			return err
		}
		if out, err := c.CombinedOutput(); err != nil {
			return fmt.Errorf("%v %s", err, out)
		}
		args := []string{}
		if h.Port > 0 {
			args = append(args, "-P", strconv.Itoa(h.Port))
		}
		args = append(args, abs, h.Address()+":.local/bin/maren.new")
		if out, err := exec.Command(hosts.SCP, args...).CombinedOutput(); err != nil {
			leaveNothing(h)
			return fmt.Errorf("scp failed: %v %s", err, out)
		}
		c, _ = h.Script("chmod +x ~/.local/bin/maren.new && mv -f ~/.local/bin/maren.new ~/.local/bin/maren", false)
		if out, err := c.CombinedOutput(); err != nil {
			leaveNothing(h)
			return fmt.Errorf("%v %s", err, out)
		}
		return nil
	}
	return fmt.Errorf("unknown host type %q", h.Type)
}

// leaveNothing removes what a failed copy may have left on a friend.
func leaveNothing(h *hosts.Host) {
	_, _, _ = runOnFriend(h, "rm -f ~/.local/bin/maren.new", 20*time.Second)
}

// hostCurlInstall lets the host download a public release itself.
func hostCurlInstall(h *hosts.Host, v string) error {
	if v == "" {
		resp, err := http.Get("https://api.github.com/repos/" + hosts.Repo + "/releases/latest")
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		var r struct {
			TagName string `json:"tag_name"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&r); err != nil || r.TagName == "" {
			return errors.New(say("could not find a maren release (run 'gh auth login', or use --binary)"))
		}
		v = r.TagName
	}
	c, err := h.Script(hosts.InstallScript(v), false)
	if err != nil {
		return err
	}
	c.Stdout, c.Stderr = os.Stdout, os.Stderr
	if err := c.Run(); err != nil {
		return fmt.Errorf("install failed: %w (the host needs curl and tar)", err)
	}
	return nil
}

// forward runs the command on a friend when it targets one, via
// --friend/--host <name> or a friend:session reference. It reports whether it handled
// the command and the exit code.
func forward(args []string) (int, bool) {
	if len(args) == 0 {
		return 0, false
	}
	switch args[0] {
	case "friend", "friends", "host", "help", "version", "--version", "-v", "-h", "--help", "__complete", "__completeNoDesc",
		"harbor-job", "harbor-tool": // a job or a tool runs where it was started (its folder is a path here)
		return 0, false
	}
	hs, err := hosts.Load()
	if err != nil {
		hs = map[string]*hosts.Host{}
	}
	host := ""
	var rest []string
	positionalSeen := false
	command, words := args[0], 1
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case (a == "--host" || a == "--friend" || a == "-H") && i+1 < len(args):
			host = args[i+1]
			i++
			continue
		case strings.HasPrefix(a, "--host="):
			host = strings.TrimPrefix(a, "--host=")
			continue
		case strings.HasPrefix(a, "--friend="):
			host = strings.TrimPrefix(a, "--friend=")
			continue
		}
		// host:session only where the first argument is a session; free
		// text (notes, questions) may contain "word:" by accident.
		if i >= words && !positionalSeen && !strings.HasPrefix(a, "-") {
			positionalSeen = true
			if h, ref, ok := hosts.SplitRef(a, hs); ok && host == "" && sessionFirst[command] {
				host, a = h, ref
			}
		}
		rest = append(rest, a)
	}
	if host == "" {
		return 0, false
	}
	if len(rest) == 0 {
		rest = []string{"list"} // maren --host box: what runs there
	}
	if inlineFiles[rest[0]] {
		// --file names a file here: its text goes along
		var err error
		if rest, err = inlineFile(rest); err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
			return 1, true
		}
	}
	h, ok := hs[host]
	if !ok {
		fmt.Fprintf(os.Stderr, sayFormat("Error: unknown friend %q (see: maren friend)\n"), host)
		return 1, true
	}
	if why := friendGuard(host, rest); why != "" {
		fmt.Fprintln(os.Stderr, "Error:", why)
		return 1, true
	}
	return runRemote(h, rest), true
}

// runRemote reaches the friend; tests stand in for it.
var runRemote = runRemoteCmd

func runRemoteCmd(h *hosts.Host, args []string) int {
	c, err := h.MarenCmd(args, isTerminal())
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		return 1
	}
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := c.Run(); err != nil {
		h.Failed(err)
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return exit.ExitCode()
		}
		fmt.Fprintln(os.Stderr, "Error:", err)
		return 1
	}
	return 0
}

func indexOf(s []string, v string) int {
	for i, x := range s {
		if x == v {
			return i
		}
	}
	return -1
}

func init() {
	f := hostAddCmd.Flags()
	f.StringVar(&hostAddOpts.wsl, "wsl", "", "WSL distribution name (see: wsl -l)")
	f.StringArrayVar(&hostAddOpts.ssh, "ssh", nil, "ssh address: user@host or an alias from ~/.ssh/config; give it again for more addresses, tried in order (e.g. LAN, then Tailscale)")
	f.IntVar(&hostAddOpts.port, "port", 0, "ssh port")
	f.StringVar(&hostAddOpts.maren, "maren", "", "maren command on the friend (default ~/.local/bin/maren)")
	hostSetupCmd.Flags().StringVar(&hostSetupOpts.version, "version", "", "release tag to install, e.g. v0.2.0 (default: this maren's version, or latest)")
	hostSetupCmd.Flags().StringVar(&hostSetupOpts.binary, "binary", "", "copy this local maren binary instead of a release")
	hostCmd.AddCommand(hostAddCmd, hostListCmd, hostRmCmd, hostSetupCmd)
	rootCmd.AddCommand(hostCmd)
	rootCmd.PersistentFlags().StringP("host", "H", "", "run the command on this friend (see: maren friend; --friend works too)")
	rootCmd.SetGlobalNormalizationFunc(friendFlag)
}

func containsFold(list []string, s string) bool {
	for _, x := range list {
		if strings.EqualFold(x, s) {
			return true
		}
	}
	return false
}

// hostProblem turns a failed ssh/wsl call into the reason and what to do.
func hostProblem(h *hosts.Host, stderr string, err error) error {
	h.Failed(err)
	msg := strings.TrimSpace(strings.ReplaceAll(stderr, "\x00", ""))
	low := strings.ToLower(msg)
	switch {
	case strings.Contains(low, "host key verification failed"), strings.Contains(low, "remote host identification has changed"):
		return errorf("ssh does not know %s's host key yet; ssh to it once by hand", h.Name)
	case strings.Contains(low, "permission denied"):
		return errorf("ssh needs a password (maren needs key login)", h.Name)
	case strings.Contains(low, "connection timed out"), strings.Contains(low, "no route to host"), strings.Contains(low, "could not resolve"):
		return fmt.Errorf("cannot reach %s over the network (%s)", h.Name, firstLine(msg))
	case strings.Contains(low, "connection refused"):
		return fmt.Errorf("%s refuses ssh (is sshd running, the port right?)", h.Name)
	case strings.Contains(low, "not found") || strings.Contains(low, "no such file"):
		return errorf("maren is not installed on %s: maren friend setup %s", h.Name, h.Name)
	}
	if ee, ok := err.(*exec.ExitError); ok && ee.ExitCode() == 127 {
		return errorf("maren is not installed on %s: maren friend setup %s", h.Name, h.Name)
	}
	if msg != "" {
		return fmt.Errorf("%s", firstLine(msg))
	}
	return err
}

func firstLine(s string) string {
	l, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(l)
}

// sessionFirst lists commands whose first argument is a session.
var sessionFirst = map[string]bool{
	"pr": true, "stop": true, "say": true, "auto-run": true,
	"answer": true, "claim": true, "wake": true,
}
