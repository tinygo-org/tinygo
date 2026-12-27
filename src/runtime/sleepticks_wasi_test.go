//go:build wasip1 || wasip2

package runtime_test

import (
	"runtime"
	"testing"
	"time"
)

// time.Sleep waits for the right time even if sleepTicks returns at once,
// because the scheduler calls sleepTicks again until the time is over.
func TestSleepTicks(t *testing.T) {
	const d = 20 * time.Millisecond
	start := time.Now()
	runtime.SleepTicksNs(int64(d))
	if elapsed := time.Since(start); elapsed < d {
		t.Errorf("slept %v, want at least %v", elapsed, d)
	}
}
