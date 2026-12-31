package deck

import (
	"strings"
	"testing"
	"time"
)

// A command in an answer is not wrapped nor barred, so a terminal copy takes the command only.
func TestAnswerCodeLineIsWholeAndUnframed(t *testing.T) {
	cmd := "az keyvault secret set --vault-name kv-example-prod-shop -n sftp-secret-private-key --file ./key.pem --description " + strings.Repeat("x", 40)
	if len(cmd) < 150 {
		t.Fatalf("test command too short: %d", len(cmd))
	}
	at := time.Now()
	rows := liveReply(renderer{W: 80}, "Ada", "harbor", at, at, "Run this, it is the key:\n"+cmd+"\nThen tell me.")
	found := false
	for _, r := range rows {
		if p := strip(r); strings.Contains(p, "az keyvault") {
			found = true
			if p != cmd {
				t.Errorf("the command row is not the command alone: %q", p)
			}
		}
		if strings.Contains(r, "Then tell me") && !strings.Contains(r, "▌") {
			t.Errorf("prose lost its bar: %q", r)
		}
	}
	if !found {
		t.Errorf("no row holds the command: %q", rows)
	}
}
