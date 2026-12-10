//go:build esp32p4

package runtime

import (
	"device/esp"
	"machine"
	"runtime/volatile"
)

const numCPU = 2

// Set (1) or clear (0) the FROM_CPU interrupt of the given core.
func signalCore(core, value uint32) {
	esp.HP_SYS.CPU_INTR_FROM_CPU[core].Set(value)
}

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

	// Configure interrupt handler.
	interruptInit()

	// Initialize main system timer used for time.Now.
	initTimer()

	// Initialize the heap, call main.main, etc.
	run()

	// Fallback: if main ever returns, hang the CPU.
	exit(0)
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
