//go:build (scheduler.asyncify || scheduler.tasks || scheduler.cores) && (gc.conservative || gc.precise)

package task

import (
	"internal/gclayout"
	"unsafe"
)

// The GC does not scan stacks as objects. It calls StackReached for each stack
// it finds, which marks the live parts.
func stackLayout() unsafe.Pointer { return gclayout.Stack.AsPtr() }

//go:linkname markRoots runtime.markRoots
func markRoots(start, end uintptr)

//go:linkname markRoot runtime.markRoot
func markRoot(addr, root uintptr)

//go:linkname stackBodySize runtime.stackBodySize
func stackBodySize(size uintptr) uintptr

//go:linkname isOnHeap runtime.isOnHeap
func isOnHeap(addr uintptr) bool

// stackOwner returns the task of the stack that ends at header, or nil. The
// owner word may be stale while another core still clears a new stack.
func stackOwner(header uintptr) *Task {
	owner := *(*uintptr)(unsafe.Pointer(header - ownerSize))
	if owner%unsafe.Alignof(owner) != 0 || !isOnHeap(owner) {
		return nil
	}
	t := (*Task)(unsafe.Pointer(owner))
	if t.state.stackEnd != header {
		return nil
	}
	return t
}

// StackReached is called by the GC when it marks the stack from start to header.
// It marks the owning task and the live part of the stack.
func StackReached(start, header uintptr) {
	t := stackOwner(header)
	if t == nil || uintptr(unsafe.Pointer(t.state.canaryPtr)) != start {
		// A stale owner, so its canaryPtr and sp are not of this stack.
		return
	}
	markRoot(0, uintptr(unsafe.Pointer(t)))
	scanStack(t, markRoots)
}
