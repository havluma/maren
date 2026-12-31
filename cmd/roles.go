package cmd

import (
	"os"
	"path/filepath"

	"github.com/havluma/maren/internal/config"
)

// vesselsDir is the one home of the vessels.
func vesselsDir() string { return config.VesselsDir() }

// roleHarbor is the role of the harbor's vessel on the oar (its log and limits;
// its model is its vessel.toml's).
const roleHarbor = "harbor"

// writeAtomic writes b to dst by a temporary file and a rename.
func writeAtomic(dst string, b []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, b, mode); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}
