package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/havluma/maren/internal/config"
)

// harborInbox is the texts waiting in the harbor's inbox, oldest first.
func harborInbox() []string {
	ents, _ := os.ReadDir(repoVesselInbox(roleHarbor))
	var out []string
	for _, e := range ents {
		if strings.HasSuffix(e.Name(), ".md") {
			b, _ := os.ReadFile(filepath.Join(repoVesselInbox(roleHarbor), e.Name()))
			out = append(out, string(b))
		}
	}
	return out
}

// testHarbor makes the harbor's folder in a home of its own.
func testHarbor(t *testing.T) {
	t.Helper()
	sagaHome(t)
	dir := harborDir()
	_ = os.MkdirAll(filepath.Join(dir, "journal"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "vessel.toml"), []byte(harborVesselToml), 0o644)
	if _, err := config.RegisterFolder(harborRepo, dir); err != nil {
		t.Fatal(err)
	}
}
