package config

import (
	"os"
	"testing"

	"github.com/havluma/maren/internal/testmain"
)

// TestMain gives the tests a throw-away maren home and keeps git quick
// (testmain.Run, #138).
func TestMain(m *testing.M) { os.Exit(testmain.Run(m)) }
