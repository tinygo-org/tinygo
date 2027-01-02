// Hand created file. DO NOT DELETE.

//go:build rp2 && (rp2040 || rp2350)

package rp2

import (
	"runtime/volatile"
	"unsafe"
)

// AtomicSet sets bits in reg with one write. It does not support SIO registers.
// See the RP2040 datasheet, section 2.1.2, and the RP2350 datasheet, section 2.1.3.
func AtomicSet(reg *volatile.Register32, bits uint32) {
	(*volatile.Register32)(unsafe.Add(unsafe.Pointer(reg), 0x2000)).Set(bits)
}

// AtomicClear clears bits in reg with one write. It does not support SIO registers.
// See the RP2040 datasheet, section 2.1.2, and the RP2350 datasheet, section 2.1.3.
func AtomicClear(reg *volatile.Register32, bits uint32) {
	(*volatile.Register32)(unsafe.Add(unsafe.Pointer(reg), 0x3000)).Set(bits)
}
