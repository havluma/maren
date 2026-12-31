package config

import "testing"

// Unset, harbor_remote and harbor_structure are not configured (no built-in
// private repo); set, they are what they say.
func TestHarborURLsConfiguredOrNot(t *testing.T) {
	var unset Global
	if u := unset.HarborRemoteURL(); u != "" {
		t.Errorf("unset harbor_remote: %q, want none", u)
	}
	if u := unset.HarborStructureURL(); u != "" {
		t.Errorf("unset harbor_structure: %q, want none", u)
	}
	set := Global{HarborRemote: " https://example.com/me/harbor.git ", HarborStructure: "https://example.com/me/structure.git"}
	if u := set.HarborRemoteURL(); u != "https://example.com/me/harbor.git" {
		t.Errorf("harbor_remote: %q", u)
	}
	if u := set.HarborStructureURL(); u != "https://example.com/me/structure.git" {
		t.Errorf("harbor_structure: %q", u)
	}
	for _, off := range []string{"none", "OFF"} {
		if u := (&Global{HarborRemote: off}).HarborRemoteURL(); u != "" {
			t.Errorf("harbor_remote %q: %q", off, u)
		}
	}
}

// NeverTrim: the harbor always; tide_never_trim adds names.
func TestNeverTrimConfiguredOrNot(t *testing.T) {
	var unset Global
	if n := unset.NeverTrim(); len(n) != 1 || !n["harbor"] {
		t.Errorf("unset: %v, want only harbor", n)
	}
	set := Global{TideNeverTrim: []string{"webapp", " shop ", ""}}
	n := set.NeverTrim()
	if len(n) != 3 || !n["harbor"] || !n["webapp"] || !n["shop"] {
		t.Errorf("set: %v", n)
	}
}
