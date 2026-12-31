package cmd

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/havluma/maren/internal/keys"
)

// maren outbox prints the remote vessel's new notes and keeps a cursor; --peek leaves it; a
// restarted outbox (its top id below the cursor) is read whole again; 401 is an error.
func TestOutboxReadsRemoteVessel(t *testing.T) {
	t.Setenv("MAREN_HOME", t.TempDir())
	t.Setenv("OWEN_HOME", os.Getenv("MAREN_HOME"))
	notes := "1 [tell from lookout · gate] open\n2 [ask from lookout · gate] shut it?\n"
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/outbox" || r.Header.Get("Authorization") != "Bearer s3cret" {
			http.Error(w, "unauthorized\nmore", http.StatusUnauthorized)
			return
		}
		w.WriteHeader(status)
		io.WriteString(w, notes)
	}))
	defer srv.Close()
	old := keys.Default
	keys.Default = tokenStore{"lookout-token": "s3cret"}
	defer func() { keys.Default = old }()
	if ok, err := setRemoteKey("vessel.lookout.url", srv.URL); !ok || err != nil {
		t.Fatalf("set: %v %v", ok, err)
	}
	defer func() { outboxPeek = false }()
	read := func(peek bool) string {
		t.Helper()
		var out bytes.Buffer
		outboxPeek = peek
		outboxCmd.SetOut(&out)
		defer outboxCmd.SetOut(nil)
		if err := outboxCmd.RunE(outboxCmd, []string{"lookout"}); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	cursor := func() string {
		b, _ := os.ReadFile(outboxCursor("lookout"))
		return strings.TrimSpace(string(b))
	}
	if got := read(false); got != notes || cursor() != "2" {
		t.Errorf("first read: %q, cursor %q", got, cursor())
	}
	notes += "3 [tell from lookout · gate] shut\n"
	if got := read(true); got != "3 [tell from lookout · gate] shut\n" || cursor() != "2" {
		t.Errorf("peek: %q, cursor %q", got, cursor())
	}
	if got := read(false); got != "3 [tell from lookout · gate] shut\n" || cursor() != "3" {
		t.Errorf("second read: %q, cursor %q", got, cursor())
	}
	if got := read(false); got != "" || cursor() != "3" {
		t.Errorf("nothing new: %q, cursor %q", got, cursor())
	}
	notes = "1 [tell from lookout · up] redeployed\n2 [tell from lookout · up] all quiet\n"
	if got := read(false); got != notes || cursor() != "2" {
		t.Errorf("restart: %q, cursor %q", got, cursor())
	}
	keys.Default = tokenStore{"lookout-token": "wrong"}
	err := outboxCmd.RunE(outboxCmd, []string{"lookout"})
	if err == nil || !strings.Contains(err.Error(), "401") || !strings.HasSuffix(err.Error(), "unauthorized") {
		t.Errorf("401: %v", err)
	}
	if err := outboxCmd.RunE(outboxCmd, []string{"nobody"}); err == nil {
		t.Error("an unknown vessel was read")
	}
}
