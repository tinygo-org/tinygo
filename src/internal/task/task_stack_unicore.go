//go:build scheduler.tasks

package task

import "runtime/interrupt"

// currentTask is the current running task, or nil if currently in the scheduler.
var currentTask *Task

// The GC only runs on the stack of the current task, and scans its live part
// from the real stack pointer (see markLiveStack). So the stack of a running
// task needs no further scanning.
const runningStackScanned = true

// Current returns the current active task.
func Current() *Task {
	return currentTask
}

// Pause suspends the current task and returns to the scheduler.
// This function may only be called when running on a goroutine stack, not when running on the system stack or in an interrupt.
func Pause() {
	// Check whether the canary (the lowest address of the stack) is still
	// valid. If it is not, a stack overflow has occurred.
	if *currentTask.state.canaryPtr != stackCanary {
		runtimeFatal("goroutine stack overflow")
	}
	if interrupt.In() {
		runtimeFatal("blocked inside interrupt")
	}
	currentTask.state.pause()
}

// Resume the task until it pauses or completes.
// This may only be called from the scheduler.
func (t *Task) Resume() {
	currentTask = t
	t.state.running = true
	t.gcData.swap()
	t.state.resume()
	t.gcData.swap()
	t.state.running = false
	currentTask = nil
	t.releaseStack()
}
