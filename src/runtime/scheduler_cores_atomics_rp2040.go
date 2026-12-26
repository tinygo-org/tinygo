//go:build rp2040 && scheduler.cores

package runtime

import (
	"device/arm"
	"runtime/interrupt"
	"runtime/volatile"
	"unsafe"
)

const rp2040CoresAtomicFastPath = true

// SIO SPINLOCK22. See the RP2040 datasheet, SIO Spinlocks.
const rp2040AtomicsSpinlockAddress = uintptr(0xd0000158)

func atomicsSpinlockBarrier() {
	arm.Asm("dmb")
}

//go:inline
func lockAtomics() interrupt.State {
	mask := interrupt.Disable()
	for (*volatile.Register32)(unsafe.Pointer(rp2040AtomicsSpinlockAddress)).Get() == 0 {
	}
	atomicsSpinlockBarrier()
	return mask
}

//go:inline
func unlockAtomics(mask interrupt.State) {
	atomicsSpinlockBarrier()
	(*volatile.Register32)(unsafe.Pointer(rp2040AtomicsSpinlockAddress)).Set(0)
	interrupt.Restore(mask)
}
