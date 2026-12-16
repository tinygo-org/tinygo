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

// stackOwner returns the task of the stack that ends before the object header
// at header, or nil if there is none.
//
// The owner word may hold anything other than a task pointer: with the cores
// scheduler the GC can reach a stack that another core has just allocated and
// is still clearing, so the word still holds whatever was in that memory
// before. Check that it is a heap pointer before following it. A task that
// does not own this stack has a different stackEnd.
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

// StackReached is called by the GC when it marks the stack that ends at header.
// It marks the owning task and the live part of the stack.
func StackReached(header uintptr) {
	t := stackOwner(header)
	if t == nil {
		return
	}
	markRoot(0, uintptr(unsafe.Pointer(t)))
	scanStack(t, markRoots)
}
