//go:build scheduler.tasks

package task

import "runtime/interrupt"

// currentTask is the current running task, or nil if currently in the scheduler.
var currentTask *Task

// currentCanary points to the stack canary of currentTask, or is nil in the scheduler.
// It is not read from the Task because a stack overflow can overwrite the Task.
var currentCanary *uintptr

// stackOverflow is set when an overflow was found and its message is printed.
var stackOverflow bool

// Current returns the current active task.
func Current() *Task {
	return currentTask
}

// CheckStack stops the program if the current goroutine has overflowed its stack.
// This function may only be called when running on a goroutine stack.
func CheckStack() {
	// Check whether the canary (the lowest address of the stack) is still
	// valid. If it is not, a stack overflow has occurred.
	if *currentCanary != stackCanary {
		stackOverflow = true
		runtimeFatal("goroutine stack overflow")
	}
}

// Pause suspends the current task and returns to the scheduler.
// This function may only be called when running on a goroutine stack, not when running on the system stack or in an interrupt.
func Pause() {
	if stackOverflow {
		// Serial output can call Gosched. Return so the whole message is printed.
		return
	}
	CheckStack()
	if interrupt.In() {
		runtimeFatal("blocked inside interrupt")
	}
	currentTask.state.pause()
}

// Resume the task until it pauses or completes.
// This may only be called from the scheduler.
func (t *Task) Resume() {
	currentTask = t
	currentCanary = t.state.canaryPtr
	t.state.running = true
	t.gcData.swap()
	t.state.resume()
	t.gcData.swap()
	t.state.running = false
	currentTask = nil
	currentCanary = nil
	t.releaseStack()
}
