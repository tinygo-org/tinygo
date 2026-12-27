//go:build am335x

package runtime

// This file implements the runtime for the AM335x when the U-Boot bootelf
// command loads and starts the program. See targets/am335x.S.

import (
	"runtime/volatile"
	"unsafe"
)

// Address 16 is in the boot ROM.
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
	stopWatchdog()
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

var (
	watchdogWWPS = (*volatile.Register32)(unsafe.Pointer(uintptr(0x44e35034)))
	watchdogWSPR = (*volatile.Register32)(unsafe.Pointer(uintptr(0x44e35048)))
)

// U-Boot starts the watchdog, which resets the board after 60 seconds.
// U-Boot drivers/watchdog/omap_wdt.c.
func stopWatchdog() {
	for _, v := range [...]uint32{0xaaaa, 0x5555} {
		watchdogWSPR.Set(v)
		for watchdogWWPS.HasBits(1 << 4) {
		}
	}
}

// U-Boot runs Timer2 as a free running 32-bit counter at 24 MHz / 8.
// U-Boot drivers/timer/omap-timer.c.
var timer2TCRR = (*volatile.Register32)(unsafe.Pointer(uintptr(0x4804003c)))

var (
	timerLow  uint32
	timerHigh uint32
)

// ticks must run at least once in the 23 minutes that the counter needs to
// overflow.
func ticks() timeUnit {
	low := timer2TCRR.Get()
	if low < timerLow {
		timerHigh++
	}
	timerLow = low
	return timeUnit(uint64(timerHigh)<<32 | uint64(low))
}

// One tick is 1/3 µs.
func ticksToNanoseconds(ticks timeUnit) int64 {
	return int64(ticks) * 1000 / 3
}

func nanosecondsToTicks(ns int64) timeUnit {
	return timeUnit(ns * 3 / 1000)
}

// There are no interrupt handlers yet, so these can be empty.

//go:linkname procPin sync/atomic.runtime_procPin
func procPin() {
}

//go:linkname procUnpin sync/atomic.runtime_procUnpin
func procUnpin() {
}

func sleepTicks(d timeUnit) {
	end := ticks() + d
	for ticks() < end {
	}
}

//export am335x_return_to_uboot
func returnToUBoot(code int)

func exit(code int) {
	returnToUBoot(code)
}

func abort() {
	returnToUBoot(1)
}
