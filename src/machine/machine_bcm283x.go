//go:build bcm2835 || bcm2836

package machine

import (
	"device/bcm"
	"runtime/volatile"
	"unsafe"
)

const deviceName = bcm.Device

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
