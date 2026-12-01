//go:build tkey

// This file implements target-specific things for the TKey.

package runtime

import (
	"device/riscv"
	"device/tkey"
	"machine"
	"runtime/volatile"
)

//export main
func main() {
	preinit()
	initPeripherals()
	run()
	exit(0)
}

// initPeripherals configures peripherals the way the runtime expects them.
func initPeripherals() {
	// prescaler value that results in 0.00001-second timer-ticks.
	// given an 18 MHz processor, a millisecond is about 18,000 cycles.
	tkey.TIMER.PRESCALER.Set(18 * machine.MHz / 100000)

	initStdio()
}

var timestamp volatile.Register32

// ticksToNanoseconds converts ticks (at 18MHz) to 10 µs.
func ticksToNanoseconds(ticks timeUnit) int64 {
	return int64(ticks) * 10000
}

// nanosecondsToTicks converts 10 µs to ticks (at 18MHz).
func nanosecondsToTicks(ns int64) timeUnit {
	return timeUnit(ns / 10000)
}

// ticks returns the current value of the timer in ticks.
func ticks() timeUnit {
	return timeUnit(timestamp.Get())
}

// sleepTicks sleeps for at least the duration d.
func sleepTicks(d timeUnit) {
	target := uint32(ticks() + d)

	tkey.TIMER.TIMER.Set(uint32(d))
	tkey.TIMER.CTRL.SetBits(tkey.TK1_MMIO_TIMER_CTRL_START)
	for tkey.TIMER.STATUS.Get() != 0 {
	}
	timestamp.Set(target)
}

func exit(code int) {
	abort()
}

func abort() {
	// Force illegal instruction to halt CPU
	riscv.Asm("unimp")
}
