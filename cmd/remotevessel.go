package cmd

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/havluma/carrier/msg"
	"github.com/spf13/cobra"

	"github.com/havluma/maren/internal/config"
	"github.com/havluma/maren/internal/keys"
)

// Remote vessels: a vessel that runs elsewhere (a container) and listens on
// HTTPS. Its address is the setting vessel.<name>.url (maren config set); its
// bearer token is the key "<name>-token" in the keyring. A message is POSTed
// to <url>/say as a head line and text, and the reply (the same shape) is
// printed and said in the vessel's voice in the console's stream.

// remoteWait is how long to wait for a remote vessel's reply.
var remoteWait = 120 * time.Second

// remoteVessels are the remote vessels by name, with their addresses.
func remoteVessels() map[string]string {
	g, err := config.LoadGlobal()
	if err != nil || g == nil {
		return nil
	}
	return g.RemoteVessels
}

// remoteVoiceFile is where what a remote vessel said is kept for the console.
func remoteVoiceFile(n string) string {
	return filepath.Join(config.Home(), "remote", n, "voice.log")
}

// remoteKey reads a setting vessel.<name>.url: name and ok.
func remoteKey(key string) (string, bool) {
	rest, ok := strings.CutPrefix(key, "vessel.")
	if !ok {
		return "", false
	}
	n, ok := strings.CutSuffix(rest, ".url")
	if !ok || !vesselName.MatchString(n) {
		return "", false
	}
	return n, true
}

// setRemoteKey handles 'config set vessel.<name>.url <address>' ("-" removes it).
func setRemoteKey(key, value string) (bool, error) {
	n, ok := remoteKey(key)
	if !ok {
		return false, nil
	}
	if n == "harbor" {
		return true, fmt.Errorf("harbor is the harbor, not a remote vessel")
	}
	value = strings.TrimSpace(value)
	if value == "-" {
		value = ""
	}
	if value != "" {
		if u, err := url.Parse(value); err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return true, fmt.Errorf("%s: use an address like https://host, not %q", key, value)
		}
		value = strings.TrimRight(value, "/")
	}
	if err := config.SetInTable("remote_vessels", n, value); err != nil {
		return true, err
	}
	if value == "" {
		info("%s removed", key)
	} else {
		info("%s = %q (its token: the key %s-token, maren seal set %s-token)", key, value, n, n)
	}
	return true, nil
}

// getRemoteKey prints 'config get vessel.<name>.url'.
func getRemoteKey(key string) (bool, error) {
	n, ok := remoteKey(key)
	if !ok {
		return false, nil
	}
	if u, set := remoteVessels()[n]; set {
		fmt.Println(u)
	} else {
		info("%s is not set", key)
	}
	return true, nil
}

// remoteSay posts text (a head line and text) to the remote vessel n at base
// and returns its reply.
func remoteSay(ctx context.Context, n, base, text string) (msg.Message, error) {
	token, err := remoteToken(n)
	if err != nil {
		return msg.Message{}, err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, remoteWait)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(base, "/")+"/say", strings.NewReader(text))
	if err != nil {
		return msg.Message{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "text/plain; charset=utf-8")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return msg.Message{}, fmt.Errorf("%s did not answer (waited up to %s): %s", n, remoteWait, strings.ReplaceAll(err.Error(), token, "…"))
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	reply, _ := msg.Parse(strings.TrimSpace(string(body)))
	if reply.From == "" {
		reply.From = n
	}
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return msg.Message{}, errorf("%s refused the token (401): maren seal set %s-token", n, n)
	case resp.StatusCode != http.StatusOK:
		return reply, fmt.Errorf("%s answered %s: %s", n, resp.Status, truncate(strings.TrimSpace(reply.Text), 300))
	}
	err = os.MkdirAll(filepath.Dir(remoteVoiceFile(n)), 0o755)
	if err == nil {
		err = appendVoice(remoteVoiceFile(n), reply)
	}
	if err != nil {
		info("could not keep the reply in the voice of %s: %v", n, err)
	}
	return reply, nil
}

// remoteToken is the bearer token of the remote vessel n: the key <n>-token.
func remoteToken(n string) (string, error) {
	token, err := keys.FromKeyring(n + "-token")
	if err != nil {
		return "", errorf("no token for %s: maren seal set %s-token", n, n)
	}
	return token, nil
}

// harborOwnName is this harbor's own name, as its vessel names it to its siblings: [collective] as
// in its vessel.toml (harbor·laptop), else harbor·<this machine> (harbor·vant). Its folder is
// $VESSEL_HARBOR in a harbor's turn and its deckhands', else the harbor's.
func harborOwnName() string {
	dir := cmp.Or(os.Getenv("VESSEL_HARBOR"), harborDir())
	return cmp.Or(harborCollective(dir), harborName+"·"+machineName())
}

// withSender gives text a head line naming its sender from, of kind k, when it has none with a
// sender (a head without one gets from); a text whose head names its sender goes as it is.
func withSender(text string, k msg.Kind, from string) string {
	m, ok := msg.Parse(text)
	switch {
	case ok && m.From != "":
		return text
	case !ok:
		m = msg.Message{Kind: k, Text: text}
	}
	m.From = from
	return msg.Format(m)
}

// sayToRemote is maren say for a remote vessel: post the typed text (with a head line that names
// its sender from, unless it has one), wait, print the reply.
func sayToRemote(cmd *cobra.Command, n, base, text string, k msg.Kind, from string) error {
	reply, err := remoteSay(cmd.Context(), n, base, withSender(text, k, from))
	if err != nil {
		if reply.Text != "" {
			fmt.Println(msg.Plain(reply))
		}
		return err
	}
	fmt.Println(msg.Plain(reply))
	return nil
}

// remoteNames are the remote vessels' names, sorted.
func remoteNames() []string {
	var out []string
	for n := range remoteVessels() {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// A voice.log past voiceLogMax is cut to its last voiceLogKeep bytes,
// whole lines only, before the next line is written.
const (
	voiceLogMax  = 1 << 20
	voiceLogKeep = 256 << 10
)

func appendVoice(path string, m msg.Message) error {
	trimVoiceLog(path)
	return msg.AppendVoice(path, time.Now(), m)
}

// trimVoiceLog keeps the end of a voice.log over voiceLogMax; a failure leaves
// the file as it was.
func trimVoiceLog(path string) {
	if fi, err := os.Stat(path); err != nil || fi.Size() <= voiceLogMax {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) <= voiceLogKeep {
		return
	}
	tail := data[len(data)-voiceLogKeep:]
	if i := bytes.IndexByte(tail, '\n'); i >= 0 {
		tail = tail[i+1:]
	}
	tmp := path + ".tmp"
	if os.WriteFile(tmp, tail, 0o644) != nil || os.Rename(tmp, path) != nil {
		_ = os.Remove(tmp)
	}
}
