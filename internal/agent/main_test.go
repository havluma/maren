package agent

import (
	"os"
	"testing"

	"github.com/havluma/maren/internal/testmain"
)

// The tests get a home of their own, so none reaches the real one.
func TestMain(m *testing.M) { os.Exit(testmain.Run(m)) }
