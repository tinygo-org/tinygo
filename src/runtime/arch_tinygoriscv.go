//go:build tinygo.riscv

package runtime

import "device/riscv"

const zeroSizeAllocPtr uintptr = 0xffff_fff0 // should be unused on most RISC-V chips

const deferExtraRegs = 1 // the frame pointer

const callInstSize = 4 // 8 without relaxation, maybe 4 with relaxation

// hasFastUnaligned indicates whether the target has instructions for unaligned load/store.
// NOTE: RISC-V technically requires unaligned load/store support somehow, but the reality is much messier.
const hasFastUnaligned = false

// preferStaticAligned indicates that the runtime should prefer unaligned load/store instructions over unaligned instructions.
const preferStaticAligned = true

// preferDynamicAligned indicates that the runtime should attempt to align loads/stores even if they will use an unaligned instruction.
const preferDynamicAligned = false

// isBigEndian indicates whether the CPU is big-endian.
const isBigEndian = false

// hasFastReverseBytes indicates whether bits.ReverseBytes is fast.
// TODO: add a check for Zbb extension when we support an applicable chip
const hasFastReverseBytes = false

// RISC-V has a maximum alignment of 16 bytes (both for RV32 and for RV64).
// Source: https://riscv.org/wp-content/uploads/2015/01/riscv-calling.pdf
func align(ptr uintptr) uintptr {
	return (ptr + 15) &^ 15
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
	procPinnedMask = riscv.DisableInterrupts()
}

//go:linkname procUnpin sync/atomic.runtime_procUnpin
func procUnpin() {
	riscv.EnableInterrupts(procPinnedMask)
}

func waitForEvents() {
	mask := riscv.DisableInterrupts()
	if runqueue := schedulerRunQueue(); runqueue == nil || !runqueue.Empty() {
		riscv.Asm("wfi")
	}
	riscv.EnableInterrupts(mask)
}
