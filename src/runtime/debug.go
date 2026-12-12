package runtime

import "internal/task"

// Stub for NumCgoCall, does not return the real value
func NumCgoCall() int {
	return 0
}

func NumGoroutine() int {
	return task.NumGoroutine()
}

// Stub for Breakpoint, does not do anything.
func Breakpoint() {
	panic("Breakpoint not supported")
}

// Stub for SetBlockProfileRate, does not do anything. TinyGo has no block
// profiler.
func SetBlockProfileRate(rate int) {
}

// Rate for the next CPU profile, or the rate of the running one with
// cpuProfileOn set.
var cpuProfileRate task.Uint32

const cpuProfileOn = 1 << 31

// SetCPUProfileRate sets the rate runtime/pprof.StartCPUProfile samples at.
// A rate of 0 clears it. Unlike Go, 0 does not stop a running profile.
func SetCPUProfileRate(hz int) {
	if hz < 0 {
		hz = 0
	}
	if hz > 1000000 {
		hz = 1000000
	}
	for {
		old := cpuProfileRate.Load()
		if hz > 0 && old != 0 {
			println("runtime: cannot set cpu profile rate until previous profile has finished.")
			return
		}
		if old&cpuProfileOn != 0 || cpuProfileRate.CompareAndSwap(old, uint32(hz)) {
			return
		}
	}
}

// Stub for SetMutexProfileFraction, does not do anything and always reports the
// previous rate as 0. TinyGo has no mutex profiler.
func SetMutexProfileFraction(rate int) int {
	return 0
}
