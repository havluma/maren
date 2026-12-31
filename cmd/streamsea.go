package cmd

import (
	"time"

	"github.com/havluma/vessel"
)

// nextWake is when the harbor's next wait of its own comes ("Thu 14:00"), "" none.
func nextWake() string {
	var next time.Time
	for _, w := range vessel.Waits(harborDir()) {
		if w.Met.IsZero() && !w.Until.IsZero() && (next.IsZero() || w.Until.Before(next)) {
			next = w.Until
		}
	}
	if next.IsZero() {
		return ""
	}
	return next.Format("Mon 15:04")
}
