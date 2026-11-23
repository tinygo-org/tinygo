//go:build cortexm && qemu

package runtime

// This file implements the Arm MPS2 AN385 Cortex-M3 board as implemented by
// QEMU.

import "device/arm"

//export Reset_Handler
func main() {
	preinit()
	initSysTick()
	initStdio()
	run()

	// Signal successful exit.
	exit(0)
}

// QEMU clocks the MPS2 boards at 25 MHz. See SYSCLK_FRQ in QEMU hw/arm/mps2.c.
func sysTickFrequency() uint32 {
	return 25_000_000
}

// The MPS2 AN385 UART0 is a CMSDK APB UART, see stdio_qemu.go.
const qemuCMSDKUART = true

func abort() {
	exit(1)
}

func exit(code int) {
	// Exit QEMU.
	if code == 0 {
		arm.SemihostingCall(arm.SemihostingReportException, arm.SemihostingApplicationExit)
	} else {
		arm.SemihostingCall(arm.SemihostingReportException, arm.SemihostingRunTimeErrorUnknown)
	}

	// Lock up forever (should be unreachable).
	for {
		arm.Asm("wfi")
	}
}
