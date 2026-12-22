//go:build scheduler.asyncify || scheduler.tasks || scheduler.cores

package task

import "unsafe"

// The last word of a stack holds the owning task as an integer, right before
// the object header, so the GC finds it without keeping the task alive.
const ownerSize = unsafe.Sizeof(uintptr(0))

func setStackOwner(t *Task) {
	*(*uintptr)(unsafe.Pointer(t.state.stackEnd - ownerSize)) = uintptr(unsafe.Pointer(t))
}
