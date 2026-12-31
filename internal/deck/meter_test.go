package deck

import (
	"strings"
	"testing"
	"time"
)

func TestMeterBytes(t *testing.T) {
	at := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	ss := []keySample{{bytes: 500}, {bytes: 100}, {bytes: 300}, {bytes: 200}, {bytes: 400}}
	got := summary(at, ss, 12345)
	if !strings.HasSuffix(got, " bytes/key p50=300 p95=500 max=500 out=12345") {
		t.Errorf("summary = %q", got)
	}
	if got, want := summary(at, nil, 77), "2026-12-02 10:00:00 keys=0 out=77"; got != want {
		t.Errorf("idle summary = %q, want %q", got, want)
	}
	if got := summary(at, nil, 0); got != "" {
		t.Errorf("quiet summary = %q, want empty", got)
	}
}
