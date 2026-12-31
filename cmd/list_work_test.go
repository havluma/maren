package cmd

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// a deckhand's row carries its work clones in the JSON: sha, and not pushed.
func TestListShowsWorkClones(t *testing.T) {
	home := t.TempDir()
	t.Setenv("MAREN_HOME", home)
	t.Setenv("OWEN_HOME", home)
	dir := filepath.Join(vesselsDir(), "wick")
	clone := filepath.Join(dir, "work", "x")
	if err := os.MkdirAll(clone, 0o755); err != nil {
		t.Fatal(err)
	}
	toml := "[vessel]\nname = \"wick\"\nkind = \"deckhand\"\npurpose = \"a test vessel\"\n"
	_ = os.WriteFile(filepath.Join(dir, "vessel.toml"), []byte(toml), 0o644)
	for _, args := range [][]string{{"init", "-q"}, {"-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "first"}} {
		if out, err := exec.Command("git", append([]string{"-C", clone}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	b, _ := json.Marshal(vesselRows())
	var rows []struct {
		Name string
		Work []struct {
			Sha    string
			Pushed bool
		}
	}
	if err := json.Unmarshal(b, &rows); err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.Name == "wick" {
			if len(r.Work) != 1 || r.Work[0].Sha == "" || r.Work[0].Pushed {
				t.Errorf("work = %+v", r.Work)
			}
			return
		}
	}
	t.Fatal("wick missing")
}
