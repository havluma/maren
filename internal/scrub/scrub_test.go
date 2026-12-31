package scrub

import (
	"strings"
	"testing"
)

func TestStringStripsWhatLooksLikeASecret(t *testing.T) {
	if got := String("token ghp_abcdefghijklmnopqrstuvwxyz0123456789"); strings.Contains(got, "ghp_") {
		t.Errorf("a token stays: %q", got)
	}
	if got := String("nothing secret here"); got != "nothing secret here" {
		t.Errorf("plain text changed: %q", got)
	}
}
