//go:build bcm2711 || bcm2835 || bcm2836 || bcm2837

package runtime

// This file implements the runtime for the BCM2835, BCM2836 and BCM2837 when
// the U-Boot bootelf command loads and starts the program. See
// targets/bcm283x.S for the startup code.

import (
	"device/bcm"
	"runtime/volatile"
	"unsafe"
)

// Address 16 is in the ARM exception vector area, below the program image.
const zeroSizeAllocPtr uintptr = 16

//go:extern _sbss
var _sbss [0]byte

//go:extern _ebss
var _ebss [0]byte

// Entry point for Go, called from _start.
//
//export main
func main() {
	preinit()
	initStdio()
	run()
	exit(0)
}

// preinit zeroes .bss. bootelf writes the image directly into RAM, so .data
// already has its initial values.
func preinit() {
	ptr := unsafe.Pointer(&_sbss)
	for ptr != unsafe.Pointer(&_ebss) {
		*(*uint32)(ptr) = 0
		ptr = unsafe.Add(ptr, 4)
	}
}

// The system timer is a free running 64-bit counter at 1 MHz.
// BCM2835 ARM Peripherals, chapter 12.
var (
	timerCLO = (*volatile.Register32)(unsafe.Pointer(uintptr(bcm.PeripheralBase + 0x3004)))
	timerCHI = (*volatile.Register32)(unsafe.Pointer(uintptr(bcm.PeripheralBase + 0x3008)))
)

func ticks() timeUnit {
	for {
		hi := timerCHI.Get()
		lo := timerCLO.Get()
		if timerCHI.Get() == hi {
			return timeUnit(uint64(hi)<<32 | uint64(lo))
		}
	}
}

// One tick is 1 µs.
func ticksToNanoseconds(ticks timeUnit) int64 {
	return int64(ticks) * 1000
}

func nanosecondsToTicks(ns int64) timeUnit {
	return timeUnit(ns / 1000)
}

// There are no interrupt handlers yet, so these can be empty.

//go:linkname procPin sync/atomic.runtime_procPin
func procPin() {
}

//go:linkname procUnpin sync/atomic.runtime_procUnpin
func procUnpin() {
}

func sleepTicks(d timeUnit) {
	core := currentCPU()
	end := ticks() + d
	for ticks() < end && !sleepWoken(core) {
	}
}
