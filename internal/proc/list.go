package proc

import (
	"os"
	"strings"
)

var selfPID = os.Getpid()

// matchName says whether exe is one of names; a name ending in * matches
// every program that starts with it.
func matchName(exe string, names []string) bool {
	for _, n := range names {
		n = strings.ToLower(n)
		if p, ok := strings.CutSuffix(n, "*"); ok {
			if strings.HasPrefix(exe, p) {
				return true
			}
		} else if exe == n {
			return true
		}
	}
	return false
}
