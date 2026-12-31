package cmd

import (
	"os"
	"testing"
)

// A kept console knows its keeper, and nothing it starts sees it.
func TestTakeKeeper(t *testing.T) {
	t.Cleanup(func() { keptBy = "" })
	t.Setenv(keeperEnv, "4242")
	takeKeeper()
	if !kept() {
		t.Error("not kept")
	}
	if v, ok := lookupEnv(keeperEnv); ok {
		t.Errorf("the keeper's pid is still in the environment: %q", v)
	}
}

func lookupEnv(k string) (string, bool) { return os.LookupEnv(k) }
