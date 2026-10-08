//go:build (gc.conservative || gc.custom || gc.precise || gc.boehm) && tinygo.wasm

package runtime

import (
	"runtime/volatile"
	"unsafe"
)

// gcStackObjects receives the address of each function's GC stack slots, so
// that LLVM keeps the stores to them. Nothing reads it.
//
//go:extern runtime.gcStackObjects
var gcStackObjects unsafe.Pointer

// trackPointer is a stub function call inserted by the compiler during IR
// construction. Calls to it are later replaced with regular stack bookkeeping
// code.
func trackPointer(ptr, alloca unsafe.Pointer)

// keepStackObjects makes LLVM assume the stack slots published in
// gcStackObjects are read.
func keepStackObjects() {
	volatile.LoadUint32((*uint32)(unsafe.Pointer(&gcStackObjects)))
}
