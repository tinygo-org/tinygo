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

// A StackRecord describes a single execution stack.
type StackRecord struct {
	Stack0 [32]uintptr // stack trace for this record, ends at first 0 entry
}

// Stack returns the stack trace associated with the record, a prefix of
// r.Stack0.
func (r *StackRecord) Stack() []uintptr {
	for i, v := range r.Stack0 {
		if v == 0 {
			return r.Stack0[0:i]
		}
	}
	return r.Stack0[0:]
}

// Stub for ThreadCreateProfile, always reports an empty profile. TinyGo has no
// thread creation profiler.
func ThreadCreateProfile(p []StackRecord) (n int, ok bool) {
	return 0, true
}
