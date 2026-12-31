package config

import (
	"strings"
	"testing"
	"time"
)

func TestParseTokens(t *testing.T) {
	for in, want := range map[string]int{"2M": 2_000_000, "1.5m": 1_500_000, "500k": 500_000, "800000": 800_000, "2_000_000": 2_000_000, "none": -1, "off": -1, "0": -1} {
		if n, err := ParseTokens(in); err != nil || n != want {
			t.Errorf("%q -> %d %v, want %d", in, n, err, want)
		}
	}
	for _, bad := range []string{"", "lots", "2G", "-5", "10"} {
		if _, err := ParseTokens(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if (&Global{}).ChoreTokens() != 2_000_000 || (*Global)(nil).ChoreTokens() != 2_000_000 {
		t.Error("default is not 2M")
	}
	if (&Global{ChoreMaxTokens: "500k"}).ChoreTokens() != 500_000 || (&Global{ChoreMaxTokens: "none"}).ChoreTokens() != -1 || (&Global{ChoreMaxTokens: "junk"}).ChoreTokens() != 2_000_000 {
		t.Error("ChoreTokens")
	}
	if v, err := globalCheck["chore_max_tokens"](" 1M "); err != nil || v != "1M" {
		t.Errorf("check: %q %v", v, err)
	}
	if _, err := globalCheck["chore_max_tokens"]("many"); err == nil {
		t.Error("check accepted many")
	}
}

// The harbor's nightly rest (#211): a token count or none, and a positive
// idle time.
func TestHarborRestSettings(t *testing.T) {
	for _, ok := range []string{"150k", " 1M ", "none"} {
		if _, err := globalCheck["harbor_rest_above"](ok); err != nil {
			t.Errorf("harbor_rest_above %q: %v", ok, err)
		}
	}
	for _, bad := range []string{"many", "500", ""} {
		_, err := globalCheck["harbor_rest_above"](bad)
		if err == nil || !strings.Contains(err.Error(), "harbor_rest_above") {
			t.Errorf("harbor_rest_above %q: %v", bad, err)
		}
	}
	if v, err := globalCheck["harbor_rest_idle"](" 2h "); err != nil || v != "2h" {
		t.Errorf("harbor_rest_idle: %q %v", v, err)
	}
	for _, bad := range []string{"0", "-1h", "soon"} {
		if _, err := globalCheck["harbor_rest_idle"](bad); err == nil {
			t.Errorf("harbor_rest_idle accepted %q", bad)
		}
	}
}

// The defaults (#211): 100k, below the oar's own compaction at 150k, so the
// nightly rest happens; 2h of quiet. A broken value falls back to them.
func TestHarborRestDefaults(t *testing.T) {
	if (*Global)(nil).HarborRestTokens() != 100_000 || (&Global{}).HarborRestTokens() != 100_000 || (&Global{HarborRestAbove: "junk"}).HarborRestTokens() != 100_000 {
		t.Error("the default is not 100k")
	}
	if (&Global{HarborRestAbove: "250k"}).HarborRestTokens() != 250_000 || (&Global{HarborRestAbove: "none"}).HarborRestTokens() != -1 {
		t.Error("HarborRestTokens does not read the setting")
	}
	if (*Global)(nil).HarborRestIdleTime() != 2*time.Hour || (&Global{}).HarborRestIdleTime() != 2*time.Hour || (&Global{HarborRestIdle: "0"}).HarborRestIdleTime() != 2*time.Hour {
		t.Error("the idle default is not 2h")
	}
	if (&Global{HarborRestIdle: "90m"}).HarborRestIdleTime() != 90*time.Minute {
		t.Error("HarborRestIdleTime does not read the setting")
	}
}
