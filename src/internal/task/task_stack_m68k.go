//go:build scheduler.tasks && m68k

package task

import "unsafe"

// calleeSavedRegs is the list of registers that must be saved and restored when
// switching between tasks. Also see task_stack_m68k.S that relies on the exact
// layout of this struct.
type calleeSavedRegs struct {
	d2 uintptr
	d3 uintptr
	d4 uintptr
	d5 uintptr
	d6 uintptr
	d7 uintptr
	a2 uintptr
	a3 uintptr
	a4 uintptr
	a5 uintptr
	a6 uintptr
	pc uintptr
}

// archInit runs architecture-specific setup for the goroutine startup.
func (s *state) archInit(r *calleeSavedRegs, fn uintptr, args unsafe.Pointer) {
	s.sp = uintptr(unsafe.Pointer(r))
	r.pc = uintptr(unsafe.Pointer(&startTask))
	r.d2 = fn
	r.d3 = uintptr(args)
}
