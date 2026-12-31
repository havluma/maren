// Package filelock holds a small file of maren's (an island's questions,
// its waits) for one change, while other maren processes may change it too.
package filelock

import (
	"errors"
	"math/rand/v2"
	"os"
	"time"
)

// Lock holds path (a lock file next to the file it guards) for one change;
// a lock older than 10s is left over. While another holder has the lock
// (it exists, or on Windows it is still open or being removed) Lock waits
// with a short, growing backoff. It gives up after 30s with the error
// busyMsg, or when Windows keeps refusing the file for 5s (then it is likely
// not a passing holder but a real denial).
func Lock(path, busyMsg string) (func(), error) {
	wait := 5 * time.Millisecond
	var refused time.Time // since when Windows refuses the file, in a row
	for start := time.Now(); ; {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			_ = f.Close()
			return func() { _ = os.Remove(path) }, nil
		}
		switch {
		case errors.Is(err, os.ErrExist):
			refused = time.Time{}
			if st, e := os.Stat(path); e == nil && time.Since(st.ModTime()) > 10*time.Second {
				if os.Remove(path) == nil {
					continue
				}
			}
		case busy(err):
			if refused.IsZero() {
				refused = time.Now()
			} else if time.Since(refused) > 5*time.Second {
				return nil, err
			}
		default:
			return nil, err
		}
		if time.Since(start) > 30*time.Second {
			return nil, errors.New(busyMsg)
		}
		time.Sleep(wait + time.Duration(rand.Int64N(int64(wait))))
		wait = min(2*wait, 50*time.Millisecond)
	}
}
