//go:build (gc.conservative || gc.custom || gc.precise || gc.boehm) && tinygo.wasm

package runtime

import (
	"internal/task"
	"runtime/volatile"
	"unsafe"
)

func gcMarkReachable() {
	markStack()
	markGlobals()
}

// gcStackObjects receives the address of each function's GC stack slots, so
// that LLVM keeps the stores to them. Nothing reads it.
//
//go:extern runtime.gcStackObjects
var gcStackObjects unsafe.Pointer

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
	// Make LLVM assume the stack slots published in gcStackObjects are read.
	volatile.LoadUint32((*uint32)(unsafe.Pointer(&gcStackObjects)))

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

// trackPointer is a stub function call inserted by the compiler during IR
// construction. Calls to it are later replaced with regular stack bookkeeping
// code.
func trackPointer(ptr, alloca unsafe.Pointer)

func gcResumeWorld() {
	// Nothing to do here (single threaded).
}
