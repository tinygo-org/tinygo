//go:build esp32p4

package runtime

import (
	"device/esp"
	"machine"
	"runtime/volatile"
)

const numCPU = 2

// numCPUInterrupts keeps the earlier P4 limit of CPU interrupts 1 through 47.
const numCPUInterrupts = 48

// TIMG0 runs from the 40MHz XTAL, set in esp32p4.S: divider 2 gives 20MHz ticks, 50ns each.
// The divider must be 2 or more. See ESP-IDF hal/esp32p4/include/hal/timer_ll.h timer_ll_set_clock_prescale.
const (
	timerDivider = 2
	nsPerTick    = 50
	timerConfig  = esp.TIMG_T_CONFIG_EN | esp.TIMG_T_CONFIG_INCREASE | timerDivider<<esp.TIMG_T_CONFIG_DIVIDER_Pos
)

// This is the function called on startup after the flash (IROM/DROM) is
// initialized and the stack pointer has been set.
//
//export main
func main() {
	// NOTE: Watchdog timers and peripheral clocks (UART0, TIMG0) were already
	// configured in call_start_cpu0 assembly before jumping here. Assembly is
	// used to avoid TinyGo's BSS-global issue where uintptr address literals
	// are stored in BSS globals that the ROM zeroes, causing load faults.

	clearbss()

	// On rev<3 chips, keep the heap below the L2-cache window.
	clampHeapEnd()

	// Configure interrupt handler.
	interruptInit()

	// Initialize main system timer used for time.Now.
	initTimer()

	// Initialize the heap, call main.main, etc.
	run()

	// Fallback: if main ever returns, hang the CPU.
	exit(0)
}

// sramEndRev0 is the ESP32-P4 rev<3 SRAM limit. The L2 cache occupies the top
// of SRAM, so ESP-IDF memory.ld.in sets SRAM_HIGH_END to
// 0x4FF40000 + 0x80000 - 256K = 0x4FF80000. On rev>=3 the linker ends SRAM at
// 0x4FFADFC0 instead.
const sramEndRev0 = 0x4FF80000

// chipRevision returns the chip revision, for example 301 for v3.1.
// ESP-IDF decodes this from EFUSE.RD_MAC_SYS2 in rtc_clk_init.c.
func chipRevision() int {
	sys2 := esp.EFUSE.RD_MAC_SYS2.Get()
	return int(((sys2>>23&1)<<2|sys2>>4&3)*100 + sys2&0xf)
}

// clampHeapEnd lowers the heap below the L2-cache window on rev<3 chips.
// It must run before initHeap, which is called from run().
func clampHeapEnd() {
	if chipRevision() < 300 && heapEnd > sramEndRev0 {
		heapEnd = sramEndRev0
	}
}

func init() {
	machine.EnableCPLL360()
	// The PSRAM driver allocates, so it runs after the heap is ready.
	startPSRAM()
	initStdio()
	checkPSRAM()
}

// sleepTicks spins until the given number of ticks have elapsed. It does not
// use the TIMG0 alarm interrupt.
func sleepTicks(d timeUnit) {
	printlock()
	machine.FlushSerial()
	printunlock()
	core := currentCPU()
	target := ticks() + d

	for ticks() < target && !sleepWoken(core) {
	}
}

// interruptMap returns the interrupt matrix register of an interrupt source.
func interruptMap(irq int) *volatile.Register32 {
	return &esp.INTERRUPT_CORE0.CORE_0_INTR_MAP[irq]
}
