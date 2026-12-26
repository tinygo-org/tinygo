//go:build bcm283x_miniuart

package machine

import (
	"device/bcm"
	"errors"
	"runtime/volatile"
	"unsafe"
)

// UART is the mini UART. U-Boot configures it for 115200 8N1, and this driver
// does not change the configuration. BCM2835 ARM Peripherals, section 2.2.
type UART struct {
	Bus *miniUARTRegs
}

type miniUARTRegs struct {
	IO  volatile.Register32 // 0x40
	IER volatile.Register32 // 0x44
	IIR volatile.Register32 // 0x48
	LCR volatile.Register32 // 0x4c
	MCR volatile.Register32 // 0x50
	LSR volatile.Register32 // 0x54
}

const (
	miniUARTLSR_DR      = 1 << 0 // data ready
	miniUARTLSR_TXEmpty = 1 << 5 // transmitter can accept at least one byte
)

var (
	DefaultUART = UART0
	UART0       = &_UART0
	_UART0      = UART{Bus: (*miniUARTRegs)(unsafe.Pointer(uintptr(bcm.PeripheralBase + 0x215040)))}
)

// Configure accepts only the configuration of U-Boot, 115200 baud, 8N1.
func (uart *UART) Configure(config UARTConfig) error {
	if !(config.BaudRate == 115200 || config.BaudRate == 0) {
		return errors.New("uart: only 115200 baud rate is supported")
	}
	return nil
}

// Write writes a slice of data bytes to the UART.
func (uart *UART) Write(data []byte) (n int, err error) {
	for _, c := range data {
		if err := uart.WriteByte(c); err != nil {
			return n, err
		}
	}
	return len(data), nil
}

// WriteByte waits until the transmitter can accept a byte, then writes c.
func (uart *UART) WriteByte(c byte) error {
	for uart.Bus.LSR.Get()&miniUARTLSR_TXEmpty == 0 {
	}
	uart.Bus.IO.Set(uint32(c))
	return nil
}

// Buffered returns 1 if the receive FIFO contains a byte, 0 otherwise.
func (uart *UART) Buffered() int {
	if uart.Bus.LSR.Get()&miniUARTLSR_DR != 0 {
		return 1
	}
	return 0
}

// ReadByte waits until the receive FIFO contains a byte, then returns it.
func (uart *UART) ReadByte() (byte, error) {
	for uart.Buffered() == 0 {
	}
	return byte(uart.Bus.IO.Get()), nil
}

// DTR is not connected on the mini UART.
func (uart *UART) DTR() bool {
	return false
}

// RTS is not connected on the mini UART.
func (uart *UART) RTS() bool {
	return false
}
