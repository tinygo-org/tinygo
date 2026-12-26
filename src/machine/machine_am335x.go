//go:build am335x

package machine

import (
	"errors"
	"runtime/volatile"
	"unsafe"
)

const deviceName = "AM335x"

const (
	PinInput PinMode = iota
	PinOutput
	PinInputPullup
	PinInputPulldown
)

type gpioRegs struct {
	_            [0x134]byte
	OE           volatile.Register32 // 0x134, 0 is output
	DATAIN       volatile.Register32 // 0x138
	DATAOUT      volatile.Register32 // 0x13c
	_            [0x50]byte
	CLEARDATAOUT volatile.Register32 // 0x190
	SETDATAOUT   volatile.Register32 // 0x194
}

// U-Boot arch/arm/include/asm/arch-am33xx/gpio.h.
var gpioBanks = [4]uintptr{0x44e07000, 0x4804c000, 0x481ac000, 0x481ae000}

func (p Pin) bank() *gpioRegs {
	return (*gpioRegs)(unsafe.Pointer(gpioBanks[p/32]))
}

const (
	padConfigBase  = 0x44e10800
	gpio1ClockCtrl = 0x44e000ac // GPIO2 and GPIO3 follow

	padGPIO        = 7 // MUX_MODE7
	padPullDisable = 1 << 3
	padPullUp      = 1 << 4
	padInputEnable = 1 << 5
)

// Runs of pins with consecutive pads. gpio-ranges in Linux am33xx-l4.dtsi.
var padRanges = [...]struct{ pin, pad, count uint8 }{
	{0, 82, 8}, {8, 52, 4}, {12, 94, 4}, {16, 71, 2}, {18, 135, 1}, {19, 108, 2},
	{21, 73, 1}, {22, 8, 2}, {26, 10, 2}, {28, 74, 1}, {29, 81, 1}, {30, 28, 2},
	{32 + 0, 0, 8}, {32 + 8, 90, 4}, {32 + 12, 12, 16}, {32 + 28, 30, 4},
	{64 + 0, 34, 18}, {64 + 18, 77, 4}, {64 + 22, 56, 10},
	{96 + 0, 66, 5}, {96 + 5, 98, 2}, {96 + 7, 75, 2}, {96 + 13, 141, 1}, {96 + 14, 100, 8},
}

// pad returns the pad configuration register, or nil if the pin has no pad.
func (p Pin) pad() *volatile.Register32 {
	for _, r := range padRanges {
		if uint8(p) >= r.pin && uint8(p)-r.pin < r.count {
			pad := uintptr(uint8(p)-r.pin) + uintptr(r.pad)
			return (*volatile.Register32)(unsafe.Pointer(padConfigBase + pad*4))
		}
	}
	return nil
}

// Configure connects the pad to the GPIO and sets the direction. It ignores
// pins that have no pad.
func (p Pin) Configure(config PinConfig) {
	pad := p.pad()
	if pad == nil {
		return
	}
	if p >= 32 {
		enableModule(gpio1ClockCtrl + uintptr(p/32-1)*4)
	}
	mask := uint32(1) << (p % 32)
	if config.Mode == PinOutput {
		p.bank().OE.ClearBits(mask)
	} else {
		p.bank().OE.SetBits(mask)
	}
	mode := uint32(padGPIO | padInputEnable)
	switch config.Mode {
	case PinInputPullup:
		mode |= padPullUp
	case PinInputPulldown:
	default:
		mode |= padPullDisable
	}
	pad.Set(mode)
}

// enableModule turns on the clock of a peripheral and waits until it is ready.
// U-Boot arch/arm/mach-omap2/am33xx/clock.c.
func enableModule(addr uintptr) {
	ctrl := (*volatile.Register32)(unsafe.Pointer(addr))
	ctrl.ReplaceBits(2, 3, 0)
	for ctrl.HasBits(3 << 16) {
	}
}

// Set drives the pin high or low.
func (p Pin) Set(high bool) {
	if high {
		p.bank().SETDATAOUT.Set(1 << (p % 32))
	} else {
		p.bank().CLEARDATAOUT.Set(1 << (p % 32))
	}
}

// Get returns the current level of the pin.
func (p Pin) Get() bool {
	return p.bank().DATAIN.HasBits(1 << (p % 32))
}

// UART is a 16550 compatible UART. U-Boot configures UART0 for 115200 8N1, and
// this driver does not change the configuration.
type UART struct {
	Bus *uartRegs
}

type uartRegs struct {
	DATA volatile.Register32 // 0x00
	_    [0x10]byte
	LSR  volatile.Register32 // 0x14
}

const (
	uartLSRDataReady = 1 << 0
	uartLSRTxEmpty   = 1 << 5
)

var (
	DefaultUART = UART0
	UART0       = &_UART0
	_UART0      = UART{Bus: (*uartRegs)(unsafe.Pointer(uintptr(0x44e09000)))}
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
		uart.WriteByte(c)
	}
	return len(data), nil
}

// WriteByte waits until the transmitter can accept a byte, then writes c.
func (uart *UART) WriteByte(c byte) error {
	for !uart.Bus.LSR.HasBits(uartLSRTxEmpty) {
	}
	uart.Bus.DATA.Set(uint32(c))
	return nil
}

// Buffered returns 1 if the receive FIFO contains a byte, 0 otherwise.
func (uart *UART) Buffered() int {
	// Programs poll Buffered while they wait for input, and the runtime must
	// read Timer2 at least once per overflow.
	nanotime()
	return int(uart.Bus.LSR.Get() & uartLSRDataReady)
}

// ReadByte waits until the receive FIFO contains a byte, then returns it.
func (uart *UART) ReadByte() (byte, error) {
	for uart.Buffered() == 0 {
	}
	return byte(uart.Bus.DATA.Get()), nil
}

// DTR is not connected.
func (uart *UART) DTR() bool {
	return false
}

// RTS is not connected.
func (uart *UART) RTS() bool {
	return false
}
