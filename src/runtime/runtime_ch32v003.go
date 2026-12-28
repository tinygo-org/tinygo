//go:build ch32v003

package runtime

import (
	"device/ch32"
	"device/riscv"
	"runtime/interrupt"
	"runtime/volatile"
	"unsafe"
)

//go:extern tinygo_ch32_vectors
var vectors [0]uintptr

//export main
func main() {
	preinit()
	initClock()

	// MCAUSE must be zero for interrupt.In.
	riscv.MCAUSE.Set(0)

	// Both mode bits are set: the entries in the vector table are addresses.
	riscv.MTVEC.Set(uintptr(unsafe.Pointer(&vectors)) | 3)

	initTicks()
	riscv.MSTATUS.SetBits(riscv.MSTATUS_MIE)

	run()
	exit(0)
}

// initClock runs the CPU at 48MHz: the 24MHz internal oscillator times two.
func initClock() {
	// One wait state is required above 24MHz.
	ch32.FLASH.ACTLR.Set(ch32.FLASH_ACTLR_LATENCY)

	ch32.RCC.CTLR.SetBits(ch32.RCC_CTLR_PLLON)
	for !ch32.RCC.CTLR.HasBits(ch32.RCC_CTLR_PLLRDY) {
	}

	// This also clears HPRE, which divides the clock by three after a reset.
	ch32.RCC.CFGR0.Set(ch32.RCC_CFGR0_SW_PLL)
	for ch32.RCC.CFGR0.Get()&ch32.RCC_CFGR0_SWS_Msk != ch32.RCC_CFGR0_SWS_PLL {
	}

	ch32.RCC.APB2PCENR.Set(ch32.RCC_APB2PCENR_AFIOEN | ch32.RCC_APB2PCENR_IOPAEN | ch32.RCC_APB2PCENR_IOPCEN | ch32.RCC_APB2PCENR_IOPDEN)
}

// tickOverflows is the number of times that SysTick has wrapped.
var tickOverflows volatile.Register32

func initTicks() {
	// SysTick sets CNTIF when CNT is equal to CMP, once in every 2^32 ticks.
	// Start at 1 because the first match must be after CNT wraps.
	ch32.SYSTICK.CMP.Set(0)
	ch32.SYSTICK.CNT.Set(1)
	ch32.SYSTICK.SR.Set(0)
	ch32.SYSTICK.CTLR.Set(ch32.SYSTICK_CTLR_STE | ch32.SYSTICK_CTLR_STIE | ch32.SYSTICK_CTLR_STCLK)
	ch32.PFIC.IENR[0].Set(1 << ch32.IRQ_SysTick)
}

//export handleInterrupt
func handleInterrupt() {
	cause := riscv.MCAUSE.Get()
	if cause != 1<<31|ch32.IRQ_SysTick {
		handleException(uint(cause))
	}
	ch32.SYSTICK.SR.Set(0)
	tickOverflows.Set(tickOverflows.Get() + 1)

	// Zero MCAUSE so that it can later be used to see whether we're in an
	// interrupt or not.
	riscv.MCAUSE.Set(0)
}

func handleException(cause uint) {
	print("fatal error: exception with mcause=")
	print(cause)
	print(" pc=")
	print(riscv.MEPC.Get())
	println()
	abort()
}

func ticks() timeUnit {
	state := interrupt.Disable()
	low := ch32.SYSTICK.CNT.Get()
	high := tickOverflows.Get()
	if ch32.SYSTICK.SR.HasBits(ch32.SYSTICK_SR_CNTIF) {
		// CNT has wrapped and handleInterrupt has not run.
		low = ch32.SYSTICK.CNT.Get()
		high++
	}
	interrupt.Restore(state)
	return timeUnit(high)<<32 | timeUnit(low)
}

// ticksToNanoseconds converts 48MHz ticks to nanoseconds.
func ticksToNanoseconds(ticks timeUnit) int64 {
	return int64(ticks) * 125 / 6
}

// nanosecondsToTicks converts nanoseconds to 48MHz ticks.
func nanosecondsToTicks(ns int64) timeUnit {
	return scaleNanoseconds(ns, 6, 125)
}

func sleepTicks(d timeUnit) {
	target := ticks() + d
	for ticks() < target {
	}
}

func exit(code int) {
	abort()
}

func abort() {
	// lock up forever
	for {
		riscv.Asm("wfi")
	}
}
