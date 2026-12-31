package cmd

import (
	"os/exec"
	"path/filepath"

	"github.com/havluma/maren/internal/config"
)

// oarBin is the oar program: beside maren (where the tide installs it), else
// on the PATH. "" when it is not installed.
func oarBin() string {
	if exe, err := runningExe(); err == nil {
		if p := filepath.Join(filepath.Dir(exe), exeName("oar")); exists(p) {
			return p
		}
	}
	if p, err := exec.LookPath("oar"); err == nil {
		return p
	}
	return ""
}

// vesselBin is the vessel command (the vessel runner; it runs vessels and
// agent turns on the oar): beside maren (where the tide installs it), else
// on the PATH. "" when it is not installed.
func vesselBin() string {
	if p := besideMaren("vessel"); p != "" {
		return p
	}
	if p, err := exec.LookPath("vessel"); err == nil {
		return p
	}
	return ""
}

// vesselRunLog is where a live vessel's process writes what it prints.
func vesselRunLog(name string) string {
	return filepath.Join(config.Home(), "vessel-runs", name+".log")
}
