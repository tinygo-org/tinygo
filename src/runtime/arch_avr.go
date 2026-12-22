//go:build avr

package runtime

import "runtime/interrupt"

const GOARCH = "arm" // avr pretends to be arm

// The bitness of the CPU (e.g. 8, 32, 64).
const TargetBits = 8

const zeroSizeAllocPtr uintptr = 16 // points into the register file or I/O sapce (which is memory mapped but shouldn't be accessed directly)

const deferExtraRegs = 1 // the frame pointer (Y register) also needs to be stored

const callInstSize = 2 // "call" is 4 bytes, "rcall" is 2 bytes

// hasFastUnaligned indicates whether the target has instructions for unaligned load/store.
// This does not actually mean anything because AVR does not have alignment.
const hasFastUnaligned = true

// preferStaticAligned indicates that the runtime should prefer unaligned load/store instructions over unaligned instructions.
// This does not actually mean anything because AVR does not have alignment.
const preferStaticAligned = false

// preferDynamicAligned indicates that the runtime should attempt to align loads/stores even if they will use an unaligned instruction.
// This does not actually mean anything because AVR does not have alignment.
const preferDynamicAligned = false

// isBigEndian indicates whether the CPU is big-endian.
const isBigEndian = false

// hasFastReverseBytes indicates whether bits.ReverseBytes is fast.
const hasFastReverseBytes = true

// Align on a word boundary.
func align(ptr uintptr) uintptr {
	// No alignment necessary on the AVR.
	return ptr
}

func getCurrentStackPointer() uintptr {
	return uintptr(stacksave())
}

// The safest thing to do here would just be to disable interrupts for
// procPin/procUnpin. Note that a global variable is safe in this case, as any
// access to procPinnedMask will happen with interrupts disabled.

var procPinnedMask interrupt.State

//go:linkname procPin sync/atomic.runtime_procPin
func procPin() {
	procPinnedMask = interrupt.Disable()
}

//go:linkname procUnpin sync/atomic.runtime_procUnpin
func procUnpin() {
	interrupt.Restore(procPinnedMask)
}

// __mulsi3 is missing from compiler-rt on AVR. It is added to
// @llvm.compiler.used so that the linker won't eliminate it.

//export __mulsi3
func __mulsi3(a, b uint32) uint32 {
	var r uint32
	for a != 0 {
		if a&1 != 0 {
			r += b
		}
		a >>= 1
		b <<= 1
	}
	return r
}
