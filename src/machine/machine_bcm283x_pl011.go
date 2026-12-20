//go:build bcm283x_pl011

package machine

import (
	"device/bcm"
	"errors"
	"runtime/volatile"
	"unsafe"
)

// UART is the PL011 UART. U-Boot configures it for 115200 8N1, and this driver
// does not change the configuration. BCM2835 ARM Peripherals, chapter 13.
type UART struct {
	Bus *pl011Regs
}

type pl011Regs struct {
	DR volatile.Register32 // 0x00
	_  [5]uint32
	FR volatile.Register32 // 0x18
}

const (
	pl011FR_RXFE = 1 << 4 // receive FIFO empty
	pl011FR_TXFF = 1 << 5 // transmit FIFO full
)

var (
	DefaultUART = UART0
	UART0       = &_UART0
	_UART0      = UART{Bus: (*pl011Regs)(unsafe.Pointer(uintptr(bcm.PeripheralBase + 0x201000)))}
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

// WriteByte waits until the transmit FIFO has space, then writes c.
func (uart *UART) WriteByte(c byte) error {
	for uart.Bus.FR.Get()&pl011FR_TXFF != 0 {
	}
	uart.Bus.DR.Set(uint32(c))
	return nil
}

// Buffered returns 1 if the receive FIFO contains a byte, 0 otherwise.
func (uart *UART) Buffered() int {
	if uart.Bus.FR.Get()&pl011FR_RXFE == 0 {
		return 1
	}
	return 0
}

// ReadByte waits until the receive FIFO contains a byte, then returns it.
func (uart *UART) ReadByte() (byte, error) {
	for uart.Buffered() == 0 {
	}
	return byte(uart.Bus.DR.Get()), nil
}

// DTR is not connected.
func (uart *UART) DTR() bool {
	return false
}

// RTS is not connected.
func (uart *UART) RTS() bool {
	return false
}
