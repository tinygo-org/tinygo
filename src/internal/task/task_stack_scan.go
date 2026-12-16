//go:build scheduler.tasks || scheduler.cores

package task

import "unsafe"

// scanStack marks the live part of the stack of t: from the saved stack
// pointer, where the callee-saved registers were pushed, up to the owner word.
// The space below it holds stale words from deeper calls that must not be
// roots.
func scanStack(t *Task, mark func(start, end uintptr)) {
	s := &t.state
	if s.canaryPtr == nil {
		return
	}
	base := uintptr(unsafe.Pointer(s.canaryPtr))
	end := s.stackEnd - ownerSize
	if s.running {
		// The saved stack pointer is stale while the task runs. Running from
		// Resume until it returns, rather than the scheduler's RunState, also
		// covers the moments around a stack switch: before the switch the old
		// sp is still valid, and after it Resume has not returned yet.
		if !runningStackScanned {
			mark(base, end)
		}
		return
	}
	sp := s.sp - spillBelowSP
	if sp < base || sp >= end {
		// Not a valid stack pointer, for example after a stack overflow. Scan
		// all of it to be safe.
		sp = base
	}
	mark(sp, end)
}
