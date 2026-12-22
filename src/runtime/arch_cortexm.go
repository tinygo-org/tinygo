//go:build cortexm

package runtime

import (
	"device/arm"
)

const GOARCH = "arm"

// The bitness of the CPU (e.g. 8, 32, 64).
const TargetBits = 32

const zeroSizeAllocPtr uintptr = 16 // part of the interrupt vector

const deferExtraRegs = 0

const callInstSize = 4 // "bl someFunction" is 4 bytes

// preferStaticAligned indicates that the runtime should prefer unaligned load/store instructions over unaligned instructions.
const preferStaticAligned = false

// preferDynamicAligned indicates that the runtime should attempt to align loads/stores even if they will use an unaligned instruction.
const preferDynamicAligned = true

// isBigEndian indicates whether the CPU is big-endian.
const isBigEndian = false

// hasFastReverseBytes indicates whether bits.ReverseBytes is fast.
const hasFastReverseBytes = true

// Align on word boundary.
func align(ptr uintptr) uintptr {
	return (ptr + 7) &^ 7
}

func getCurrentStackPointer() uintptr {
	return uintptr(stacksave())
}

// The safest thing to do here would just be to disable interrupts for
// procPin/procUnpin. Note that a global variable is safe in this case, as any
// access to procPinnedMask will happen with interrupts disabled.

var procPinnedMask uintptr

//go:linkname procPin sync/atomic.runtime_procPin
func procPin() {
	procPinnedMask = arm.DisableInterrupts()
}

//go:linkname procUnpin sync/atomic.runtime_procUnpin
func procUnpin() {
	arm.EnableInterrupts(procPinnedMask)
}
