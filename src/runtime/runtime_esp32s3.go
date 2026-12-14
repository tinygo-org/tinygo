//go:build esp32s3

package runtime

import (
	"device/esp"
	"device/xtensa"
	"machine"
	"runtime/interrupt"
	"runtime/volatile"
	"unsafe"
)

// TIMG0 counts at 40MHz. The 80MHz APB clock is divided by 2.
const (
	timerDivider = 2
	nsPerTick    = 25
	timerConfig  = esp.TIMG_T_CONFIG_EN | esp.TIMG_T_CONFIG_INCREASE | timerDivider<<esp.TIMG_T_CONFIG_DIVIDER_Pos
)

const numCPU = 2

// Set (1) or clear (0) the FROM_CPU interrupt of the given core.
func signalCore(core, value uint32) {
	esp.SYSTEM.CPU_INTR_FROM_CPU[core].Set(value)
}

// This is the function called on startup after the flash (IROM/DROM) is
// initialized and the stack pointer has been set.
//
//export main
func main() {
	// This initialization configures the following things:
	// * It disables all watchdog timers. They might be useful at some point in
	//   the future, but will need integration into the scheduler. For now,
	//   they're all disabled.
	// * It sets the CPU frequency to 240MHz, which is the maximum speed allowed
	//   for this CPU. Lower frequencies might be possible in the future, but
	//   running fast and sleeping quickly is often also a good strategy to save
	//   power.
	// TODO: protect certain memory regions, especially the area below the stack
	// to protect against stack overflows. See
	// esp_cpu_configure_region_protection in ESP-IDF.

	// Disable RTC watchdog.
	esp.RTC_CNTL.WDTWPROTECT.Set(0x50D83AA1)
	esp.RTC_CNTL.WDTCONFIG0.Set(0)
	esp.RTC_CNTL.WDTWPROTECT.Set(0x0) // Re-enable write protect

	// Disable Timer Group 1 watchdog.
	esp.TIMG1.WDTWPROTECT.Set(0x50D83AA1) // write protect
	esp.TIMG1.WDTCONFIG0.Set(0)           // disable TG1 WDT
	esp.TIMG1.WDTWPROTECT.Set(0x0)        // Re-enable write protect

	// Disable Timer Group 0 watchdog.
	esp.TIMG0.WDTWPROTECT.Set(0x50D83AA1) // write protect
	esp.TIMG0.WDTCONFIG0.Set(0)           // disable TG0 WDT
	esp.TIMG0.WDTWPROTECT.Set(0x0)        // Re-enable write protect

	// Disable super watchdog.
	esp.RTC_CNTL.SWD_WPROTECT.Set(0x8F1D312A)
	esp.RTC_CNTL.SWD_CONF.Set(esp.RTC_CNTL_SWD_CONF_SWD_DISABLE)
	esp.RTC_CNTL.SWD_WPROTECT.Set(0x0) // Re-enable write protect

	// Change CPU frequency from 20MHz to 80MHz, by switching from the XTAL to the
	// PLL clock source (see table "CPU Clock Frequency" in the reference manual).
	esp.SYSTEM.SetSYSCLK_CONF_SOC_CLK_SEL(1)

	// Change CPU frequency from 80MHz to 240MHz by setting SYSTEM_PLL_FREQ_SEL to
	// 1 and SYSTEM_CPUPERIOD_SEL to 2 (see table "CPU Clock Frequency" in the
	// reference manual).
	// We do this gradually to allow PLL and system to stabilize.
	esp.SYSTEM.SetCPU_PER_CONF_PLL_FREQ_SEL(1)

	// First switch to 160MHz (intermediate step)
	esp.SYSTEM.SetCPU_PER_CONF_CPUPERIOD_SEL(1)
	// Small delay to let PLL stabilize at 160MHz
	for i := 0; i < 1000; i++ {
		_ = esp.SYSTEM.CPU_PER_CONF.Get()
	}

	// Now switch to 240MHz
	esp.SYSTEM.SetCPU_PER_CONF_CPUPERIOD_SEL(2)
	// Small delay to let PLL stabilize at 240MHz
	for i := 0; i < 1000; i++ {
		_ = esp.SYSTEM.CPU_PER_CONF.Get()
	}

	// Let WAITI gate the CPU clock, the reset value 1 keeps it running. TRM v1.8 Register 17.3,
	// ESP-IDF components/esp_hw_support/port/esp32s3/rtc_init.c rtc_init, cpu_waiti_clk_gate.
	esp.SYSTEM.SetCPU_PER_CONF_CPU_WAIT_MODE_FORCE_ON(0)

	// Clear bss. Repeat many times while we wait for cpu/clock to stabilize
	for x := 0; x < 30; x++ {
		clearbss()
	}

	// Initialize PSRAM if the machine.psram build tag is set.
	startPSRAM()

	// Initialize main system timer used for time.Now.
	initTimer()

	// Set up the Xtensa interrupt vector table.
	interruptInit()

	// Initialize timer alarm interrupt for the scheduler.
	initTimerInterrupt()

	// Initialize the heap, call main.main, etc.
	run()

	// Fallback: if main ever returns, hang the CPU.
	exit(0)
}

func init() {
	// Initialize UART.
	initStdio()
	checkPSRAM()
}

// interruptInit installs the Xtensa vector table by writing its address
// to the VECBASE special register and ensures all CPU interrupts are
// initially disabled.
func interruptInit() {
	// Disable all CPU interrupts while we configure.
	xtensa.WriteINTENABLE(0)

	// Write the vector table address to VECBASE (SR 231).
	xtensa.WriteVECBASE(uintptr(unsafe.Pointer(&_vector_table)))

	// Clear PS.EXCM and PS.INTLEVEL so that level-1 interrupts can fire.
	// The ROM bootloader leaves PS.EXCM=1 (exception mode), which masks
	// all interrupts at level ≤ EXCMLEVEL (level 1 on ESP32-S3).
	// PS.INTLEVEL may also be non-zero. Both must be 0 for peripheral
	// interrupts to trigger.
	//
	// We also set PS.UM=1 (bit 5) so that level-1 interrupts route to
	// the User exception vector at VECBASE+0x340, where our handler lives.
	// With PS.UM=0 (the ROM default), they would go to the Kernel exception
	// vector at VECBASE+0x300 which is an infinite-loop stub.
	ps := xtensa.ReadPS()
	ps &^= 0x1F // clear INTLEVEL (bits 0-3) and EXCM (bit 4)
	ps |= 0x20  // set PS.UM (bit 5) — use User exception vector
	xtensa.EnableInterrupts(ps)
}

//go:extern _vector_table
var _vector_table [0]uintptr

//go:extern _sbss
var _sbss [0]byte

//go:extern _ebss
var _ebss [0]byte

// CPU interrupt number used for the TIMG0 timer alarm.
const timerAlarmCPUInterrupt = 9

var interruptPending [numCPU]volatile.Register8

func signalInterrupt() {
	interruptPending[currentCPU()].Set(1)
}

var timerAlarmInterrupt interrupt.Interrupt

// timerAlarmHandler clears the timer interrupt at the peripheral level
// and disables INT_ENA to prevent level-triggered re-assertion.
func timerAlarmHandler(interrupt.Interrupt) {
	esp.TIMG0.INT_ENA.ClearBits(esp.TIMG_INT_ENA_T0)
	esp.TIMG0.INT_CLR.Set(esp.TIMG_INT_CLR_T0)
}

// initTimerInterrupt routes the TIMG0 timer 0 alarm interrupt to a CPU
// interrupt and registers a handler that clears the alarm flag.
func initTimerInterrupt() {
	// Clear any stale timer interrupt before enabling.
	esp.TIMG0.INT_CLR.Set(esp.TIMG_INT_CLR_T0)

	// Map the TIMG0 T0 peripheral interrupt to a CPU interrupt line.
	esp.INTERRUPT_CORE0.CORE_0_INTR_MAP[esp.IRQ_TG0_T0_LEVEL].Set(timerAlarmCPUInterrupt)

	// Register the interrupt handler and enable it once.
	timerAlarmInterrupt = interrupt.New(timerAlarmCPUInterrupt, timerAlarmHandler)
	timerAlarmInterrupt.Enable()
}

// sleepTicks waits until the given number of ticks have elapsed. Between
// the checks it calls waitForInterrupt.
func sleepTicks(d timeUnit) {
	printlock()
	machine.FlushSerial()
	printunlock()
	core := currentCPU()
	target := ticks() + d
	for ticks() < target {
		// Set the alarm to fire at the target tick count.
		interruptPending[core].Set(0)

		esp.TIMG0.T[0].ALARMLO.Set(uint32(target))
		esp.TIMG0.T[0].ALARMHI.Set(uint32(target >> 32))

		// Enable the alarm (auto-clears when alarm fires).
		esp.TIMG0.T[0].CONFIG.SetBits(esp.TIMG_T_CONFIG_ALARM_EN)

		// Re-enable the timer interrupt (handler disables INT_ENA).
		esp.TIMG0.INT_CLR.Set(esp.TIMG_INT_CLR_T0)
		esp.TIMG0.INT_ENA.SetBits(esp.TIMG_INT_ENA_T0)

		// Wait for any interrupt (timer alarm or other) or timeout.
		for interruptPending[core].Get() == 0 {
			if ticks() >= target || sleepWoken(core) {
				return
			}
			waitForInterrupt(core)
		}
	}
}
