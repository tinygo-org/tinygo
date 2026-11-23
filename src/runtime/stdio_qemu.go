//go:build (cortexm || tinygo.riscv) && qemu

package runtime

import (
	"runtime/volatile"
	"unsafe"
)

// UART0 registers, which QEMU connects to its stdin and stdout with -nographic.
// cortex-m-qemu has a CMSDK APB UART (Arm DDI 0479C section 4.3, QEMU
// hw/char/cmsdk-apb-uart.c) and riscv-qemu an NS16550A (QEMU hw/char/serial.c).
var (
	cmsdkData         = (*volatile.Register32)(unsafe.Pointer(uintptr(0x40004000)))
	cmsdkState        = (*volatile.Register32)(unsafe.Pointer(uintptr(0x40004004)))
	cmsdkCtrl         = (*volatile.Register32)(unsafe.Pointer(uintptr(0x40004008)))
	cmsdkBaudDiv      = (*volatile.Register32)(unsafe.Pointer(uintptr(0x40004010)))
	ns16550Data       = (*volatile.Register8)(unsafe.Pointer(uintptr(0x10000000)))
	ns16550LineStatus = (*volatile.Register8)(unsafe.Pointer(uintptr(0x10000005)))
)

func putchar(c byte) {
	if qemuCMSDKUART {
		cmsdkPutchar(c)
	} else {
		ns16550Data.Set(c)
	}
}

// cmsdkPutchar waits until the TX buffer is not full, because QEMU drops a byte
// written to a full buffer.
//
//go:noinline
func cmsdkPutchar(c byte) {
	for cmsdkState.Get()&1 != 0 { // TX buffer full
	}
	cmsdkData.Set(uint32(c))
}

func getchar() byte {
	for !uartReceived() {
		Gosched()
	}
	if qemuCMSDKUART {
		return byte(cmsdkData.Get())
	}
	return ns16550Data.Get()
}

func buffered() int {
	if uartReceived() {
		return 1
	}
	return 0
}

// uartReceived reports whether a byte is waiting. The CMSDK UART sets STATE
// bit 1 (RX buffer full) and the NS16550A sets line status bit 0 (data ready).
func uartReceived() bool {
	if qemuCMSDKUART {
		return cmsdkState.Get()&(1<<1) != 0
	}
	return ns16550LineStatus.Get()&1 != 0
}

// initStdio enables the CMSDK UART transmitter and receiver. QEMU drops a byte
// that is written while the transmitter is disabled. QEMU stops reading input
// while the receiver is disabled and starts again only when DATA is read, so
// initStdio reads DATA once.
func initStdio() {
	if qemuCMSDKUART {
		cmsdkBaudDiv.Set(16)
		cmsdkCtrl.Set(1<<0 | 1<<1) // TX and RX enable
		cmsdkData.Get()
	}
}
