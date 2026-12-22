//go:build scheduler.tasks || scheduler.cores

package task

import "unsafe"

// scanStack marks the stack of t from the saved sp up to the owner word.
// The words below sp are stale and must not be roots.
func scanStack(t *Task, mark func(start, end uintptr)) {
	s := &t.state
	if s.canaryPtr == nil {
		return
	}
	base := uintptr(unsafe.Pointer(s.canaryPtr))
	end := s.stackEnd - ownerSize
	if base >= end {
		return
	}
	if s.running {
		// The saved sp is stale. markLiveStack scanned the GC's own task, other
		// running tasks are scanned whole.
		if t != Current() {
			mark(base, end)
		}
		return
	}
	sp := s.sp - StackSpillBelowSP
	if sp < base || sp >= end {
		// Not a valid sp, for example after a stack overflow.
		sp = base
	}
	mark(sp, end)
}
