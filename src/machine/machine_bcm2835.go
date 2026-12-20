//go:build bcm2835

package machine

import (
	"device/bcm"
	"errors"
	"runtime/volatile"
	"unsafe"
)

const deviceName = "BCM2835"

const (
	PinInput PinMode = iota
	PinOutput
)

// GPIO registers. BCM2835 ARM Peripherals, section 6.1.
type gpioRegs struct {
	GPFSEL [6]volatile.Register32 // 0x00
	_      uint32
	GPSET  [2]volatile.Register32 // 0x1c
	_      uint32
	GPCLR  [2]volatile.Register32 // 0x28
	_      uint32
	GPLEV  [2]volatile.Register32 // 0x34
}

var gpio = (*gpioRegs)(unsafe.Pointer(uintptr(bcm.PeripheralBase + 0x200000)))

// Configure sets the pin to input or output.
func (p Pin) Configure(config PinConfig) {
	fn := uint32(0)
	if config.Mode == PinOutput {
		fn = 1
	}
	sel := &gpio.GPFSEL[p/10]
	shift := (uint32(p) % 10) * 3
	sel.Set(sel.Get()&^(0x7<<shift) | fn<<shift)
}

// Set drives the pin high or low.
func (p Pin) Set(high bool) {
	if high {
		gpio.GPSET[p/32].Set(1 << (p % 32))
	} else {
		gpio.GPCLR[p/32].Set(1 << (p % 32))
	}
}

// Get returns the current level of the pin.
func (p Pin) Get() bool {
	return gpio.GPLEV[p/32].HasBits(1 << (p % 32))
}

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
