//go:build wasip1 || wasip2

package runtime

func SleepTicksNs(ns int64) {
	sleepTicks(nanosecondsToTicks(ns))
}
