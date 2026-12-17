//go:build cortexm && qemu

package machine

import (
	"runtime/volatile"
	"unsafe"
)

const deviceName = "cortex-m-qemu"

func (p Pin) Set(high bool) {
	// no pins defined
}

// UART is a CMSDK APB UART, Arm DDI 0479C section 4.3. QEMU connects UART0 of
// the mps2-an385 machine to its stdin and stdout, see hw/char/cmsdk-apb-uart.c.
type UART struct {
	Bus *cmsdkUART
}

type cmsdkUART struct {
	DATA     volatile.Register32
	STATE    volatile.Register32
	CTRL     volatile.Register32
	INTCLEAR volatile.Register32
	BAUDDIV  volatile.Register32
}

const (
	cmsdkStateTXFull = 1 << 0
	cmsdkStateRXFull = 1 << 1
	cmsdkCtrlTXEn    = 1 << 0
	cmsdkCtrlRXEn    = 1 << 1
)

var (
	DefaultUART = UART0
	UART0       = &_UART0
	_UART0      = UART{Bus: (*cmsdkUART)(unsafe.Pointer(uintptr(0x40004000)))}
)

// Configure enables the transmitter and receiver. QEMU drops a byte written
// while TX is disabled and holds input until DATA is read.
func (uart *UART) Configure(config UARTConfig) error {
	if config.BaudRate == 0 {
		config.BaudRate = 115200
	}
	// The mps2-an385 clock is 25 MHz, see SYSCLK_FRQ in QEMU hw/arm/mps2.c.
	uart.Bus.BAUDDIV.Set(25_000_000 / config.BaudRate)
	uart.Bus.CTRL.Set(cmsdkCtrlTXEn | cmsdkCtrlRXEn)
	if uart.Bus.STATE.Get()&cmsdkStateRXFull == 0 {
		uart.Bus.DATA.Get()
	}
	return nil
}

// WriteByte waits until the TX buffer is not full, because QEMU drops a byte
// written to a full buffer.
//
//go:noinline
func (uart *UART) WriteByte(c byte) error {
	for uart.Bus.STATE.Get()&cmsdkStateTXFull != 0 {
	}
	uart.Bus.DATA.Set(uint32(c))
	return nil
}

func (uart *UART) Write(data []byte) (n int, err error) {
	for _, c := range data {
		uart.WriteByte(c)
	}
	return len(data), nil
}

func (uart *UART) Buffered() int {
	if uart.Bus.STATE.Get()&cmsdkStateRXFull != 0 {
		return 1
	}
	return 0
}

func (uart *UART) ReadByte() (byte, error) {
	if uart.Buffered() == 0 {
		return 0, errNoByte
	}
	return byte(uart.Bus.DATA.Get()), nil
}
