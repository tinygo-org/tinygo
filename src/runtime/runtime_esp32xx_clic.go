//go:build esp32c5 || esp32p4

package runtime

import (
	"device/esp"
	"device/riscv"
	"runtime/interrupt"
	"runtime/volatile"
	"unsafe"
)

// interruptInit initializes the interrupt controller.
//
// The ESP32-C5 and ESP32-P4 use a hybrid interrupt architecture:
//   - INTMTX: routes peripheral IRQs to CPU interrupt lines
//   - CLIC (at 0x20800000): provides per-source vectored dispatch and priority
//
// For initial bring-up, we use the INTMTX routing with a CLIC configuration
// modeled after the ESP32-C6's PLIC handler pattern.
func interruptInit() {
	mie := riscv.DisableInterrupts()

	// Reset all CLIC interrupt priorities to zero.
	for i := uintptr(1); i < numCPUInterrupts; i++ {
		esp.CLIC.SetPriority(i, 0)
	}

	// Default threshold is 0, matching ESP-IDF's RVHAL_INTR_ENABLE_THRESH:
	// any interrupt with priority >= 1 is delivered, while priority 0 masks
	// it (used by the handler to avoid re-entry).
	esp.CLIC.SetThreshold(0)

	// Set the interrupt vector base address.
	// Set MODE field to 1 — a vector base address (classic vectored table whose
	// entries are jump instructions, e.g. `j handleInterruptASM`).
	// Note that this address must be aligned to 256 bytes.
	riscv.MTVEC.Set((uintptr(unsafe.Pointer(&_vector_table))) | 1)

	// Enable machine-mode interrupts via mie CSR.
	riscv.MIE.Set(0xffffffff)

	// Globally enable machine-mode interrupts (MSTATUS.MIE).
	// The ROM bootloader may leave this cleared (as the C6 ROM does).
	_ = mie
	riscv.MSTATUS.SetBits(riscv.MSTATUS_MIE)
}

// CPU interrupt number used for the TIMG0 timer alarm.
const timerAlarmCPUInterrupt = 9

var interruptPending volatile.Register8

func signalInterrupt() {
	interruptPending.Set(1)
}

// initTimerInterrupt routes the TIMG0 timer 0 alarm interrupt to a CPU
// interrupt and registers a handler.
func initTimerInterrupt() {
	// Map the TIMG0 T0 peripheral interrupt to the CLIC source for CPU
	// interrupt number `timerAlarmCPUInterrupt`.  The INTMTX map register holds
	// the CLIC source index, which is cpu_number + CLIC_EXT_INTR_NUM_OFFSET
	// (the first 16 CLIC sources are internal/local).
	esp.INTERRUPT_CORE0.CORE_0_INTR_MAP[esp.IRQ_TG0_T0_LEVEL].Set(timerAlarmCPUInterrupt + esp.CLICExtIntrNumOffset)

	// Enable T0 interrupt at the timer group level.
	esp.TIMG0.INT_ENA.SetBits(esp.TIMG_INT_ENA_T0)

	// Register the interrupt handler.
	interrupt.New(timerAlarmCPUInterrupt, func(interrupt.Interrupt) {
		esp.TIMG0.INT_CLR.Set(esp.TIMG_INT_CLR_T0)
	})

	// Enable the CPU interrupt via the CLIC.
	mie := riscv.DisableInterrupts()

	// Clear any stale pending bit.
	esp.CLIC.ClearPending(timerAlarmCPUInterrupt)

	// Set edge-triggered.
	esp.CLIC.SetAttr(timerAlarmCPUInterrupt, esp.CLICAttrEdge)

	// Set priority above threshold.
	esp.CLIC.SetPriority(timerAlarmCPUInterrupt, 10)

	riscv.Fence()

	// Enable this interrupt in the CLIC.
	esp.CLIC.SetEnable(timerAlarmCPUInterrupt, true)

	riscv.EnableInterrupts(mie)
}

//go:extern _vector_table
var _vector_table [0]uintptr
