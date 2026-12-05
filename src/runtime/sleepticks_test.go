package runtime_test

import (
	"runtime"
	"testing"
)

func TestNanosecondsToTicksRoundUp(t *testing.T) {
	for _, ns := range []int64{1, 25, 999, 1000, 1001, 1501, 1000001} {
		got := runtime.NanosecondsToTicksRoundUp(ns)
		if runtime.TicksToNanoseconds(got) < ns {
			t.Errorf("NanosecondsToTicksRoundUp(%d) is below the duration", ns)
			continue
		}
		if got > 0 && runtime.TicksToNanoseconds(got-1) >= ns {
			t.Errorf("NanosecondsToTicksRoundUp(%d) is not the minimum number of ticks", ns)
		}
	}
}

func TestNanosecondsToSleepTicks(t *testing.T) {
	coarseTicks := runtime.TicksToNanoseconds(1) != 1
	for _, ns := range []int64{1, 25, 999, 1000, 1001, 1501, 1000001} {
		want := runtime.NanosecondsToTicksRoundUp(ns)
		if coarseTicks {
			want++
		}
		if got := runtime.NanosecondsToSleepTicks(ns); got != want {
			t.Errorf("NanosecondsToSleepTicks(%d) = %d, want %d", ns, got, want)
		}
	}
}
