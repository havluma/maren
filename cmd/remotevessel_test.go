package cmd

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/havluma/carrier/msg"
	"github.com/havluma/maren/internal/keys"
)

// say to a remote vessel names the sender in a head line: this harbor (its collective name,
// else harbor·<machine>), or --from; a text that has a head line already goes as it is.
func TestSayToRemoteNamesSender(t *testing.T) {
	t.Setenv("MAREN_HOME", t.TempDir())
	t.Setenv("OWEN_HOME", os.Getenv("MAREN_HOME"))
	t.Setenv("MAREN_SEAL_NAME", "vant")
	harbor := t.TempDir()
	t.Setenv("VESSEL_HARBOR", harbor)
	var gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		in, _ := msg.Parse(gotBody)
		io.WriteString(w, msg.Format(msg.Message{Kind: msg.Tell, From: "lookout", To: in.From, Text: "ok"}))
	}))
	defer srv.Close()
	old := keys.Default
	keys.Default = tokenStore{"lookout-token": "s3cret"}
	defer func() { keys.Default = old }()
	if ok, err := setRemoteKey("vessel.lookout.url", srv.URL); !ok || err != nil {
		t.Fatalf("set: %v %v", ok, err)
	}
	defer func() { sayOpts.from, sayOpts.as = "", "" }()
	say := func(from, as, text string) msg.Message {
		t.Helper()
		sayOpts.from, sayOpts.as, gotBody = from, as, ""
		if err := sayCmd.RunE(sayCmd, []string{"lookout", text}); err != nil {
			t.Fatal(err)
		}
		m, ok := msg.Parse(gotBody)
		if !ok {
			t.Fatalf("posted no head line: %q", gotBody)
		}
		return m
	}
	// (a) plain text: from this harbor, harbor·vant (carried as harbor-vant)
	if m := say("", "", "who are you?"); m.From != "harbor-vant" || m.Kind != msg.Tell || m.Text != "who are you?" {
		t.Errorf("plain: %+v (%q)", m, gotBody)
	}
	if m := say("", "ask", "who are you?"); m.From != "harbor-vant" || m.Kind != msg.Ask {
		t.Errorf("--as ask: %+v (%q)", m, gotBody)
	}
	// its collective name, when its vessel.toml says one (the laptop: harbor·laptop)
	if err := os.WriteFile(harbor+"/vessel.toml", []byte("[vessel]\nname = \"harbor\"\n\n[collective]\nas = \"harbor·laptop\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if m := say("", "", "hello"); m.From != "harbor-laptop" {
		t.Errorf("collective: %+v (%q)", m, gotBody)
	}
	// (b) --from names another sender
	if m := say("x", "", "hello"); m.From != "x" || m.Text != "hello" {
		t.Errorf("--from x: %+v (%q)", m, gotBody)
	}
	// (c) a text with a head line goes unchanged
	headed := "[ask from ada → lookout · the gate]\nis it open?"
	if say("x", "tell", headed); gotBody != headed {
		t.Errorf("headed: posted %q, want %q", gotBody, headed)
	}
}

type tokenStore map[string]string

func (s tokenStore) Get(n string) (string, error) {
	if v, ok := s[n]; ok {
		return v, nil
	}
	return "", keys.ErrNotFound
}
func (tokenStore) Where() string { return "test" }

// A remote vessel is set by vessel.<name>.url; say posts the typed message
// with the bearer token, prints the reply and keeps it in the vessel's voice.
func TestSayToRemoteVessel(t *testing.T) {
	t.Setenv("MAREN_HOME", t.TempDir())
	t.Setenv("OWEN_HOME", os.Getenv("MAREN_HOME"))
	var gotAuth, gotBody, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotAuth, gotBody, gotPath = r.Header.Get("Authorization"), string(b), r.URL.Path
		io.WriteString(w, "[tell from lookout → the harbor · hi]\nAll quiet.")
	}))
	defer srv.Close()
	old := keys.Default
	keys.Default = tokenStore{"lookout-token": "s3cret"}
	defer func() { keys.Default = old }()

	if ok, err := setRemoteKey("vessel.lookout.url", srv.URL+"/"); !ok || err != nil {
		t.Fatalf("set: %v %v", ok, err)
	}
	if got := remoteVessels()["lookout"]; got != srv.URL {
		t.Fatalf("url = %q", got)
	}
	if ok, err := setRemoteKey("vessel.lookout.url", "nonsense"); !ok || err == nil {
		t.Errorf("a bad address was taken: %v", err)
	}
	sayOpts.as = "ask"
	defer func() { sayOpts.as = "" }()
	if err := sayCmd.RunE(sayCmd, []string{"lookout", "who", "are", "you?"}); err != nil {
		t.Fatal(err)
	}
	if gotPath != "/say" || gotAuth != "Bearer s3cret" || !strings.HasPrefix(gotBody, "[ask from ") || !strings.HasSuffix(gotBody, "\nwho are you?") {
		t.Errorf("posted %q %q %q", gotPath, gotAuth, gotBody)
	}
	voice, err := os.ReadFile(remoteVoiceFile("lookout"))
	if err != nil || !strings.Contains(string(voice), "All quiet.") || strings.Contains(string(voice), "s3cret") {
		t.Errorf("voice = %q (%v)", voice, err)
	}
	found := false
	for _, v := range knownVessels() {
		found = found || (v.Name == "lookout" && v.Voice == remoteVoiceFile("lookout"))
	}
	if !found {
		t.Error("the console does not listen to the lookout")
	}
}
