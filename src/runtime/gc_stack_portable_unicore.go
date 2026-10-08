//go:build (gc.conservative || gc.custom || gc.precise || gc.boehm) && tinygo.wasm && !scheduler.threads

package runtime

import "internal/task"

func gcMarkReachable() {
	markStack()
	markGlobals()
}

// markStack marks all root pointers found on the stack.
//
//   - Goroutine stacks are heap allocated. The GC scans the live part of each
//     one it reaches, or scans it as a whole object where it cannot.
//   - The system stack (aka startup stack) is not heap allocated, so even
//     though it may be referenced it will not be scanned by default.
//
// The compiler stores pointers that are live across a GC in stack slots, which
// are scanned along with the rest of the stack.
func markStack() {
	keepStackObjects()

	// Scan the system stack.
	var sysSP uintptr
	if task.OnSystemStack() {
		// We are on the system stack.
		// Use the current stack pointer.
		sysSP = getCurrentStackPointer()
	} else {
		// We are in a goroutine.
		// Use the saved stack pointer.
		sysSP = savedStackPointer
	}
	markRoots(sysSP, stackTop)
}

func gcResumeWorld() {
	// Nothing to do here (single threaded).
}
