//go:build bcm2711 || bcm2835 || bcm2836 || bcm2837

package machine

import (
	"device/bcm"
	"internal/task"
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

// Pins from 128 are the GPIO expander of the VideoCore firmware.
// https://github.com/raspberrypi/firmware/wiki/Mailbox-property-interface
const firmwarePinBase = 128

// Protects GPFSEL between cores, because 10 pins share one register.
var gpfselLock task.PMutex

// Configure sets the pin to input or output. The firmware configures its own
// pins.
func (p Pin) Configure(config PinConfig) {
	if firmwarePins && p >= firmwarePinBase {
		return
	}
	fn := uint32(0)
	if config.Mode == PinOutput {
		fn = 1
	}
	sel := &gpio.GPFSEL[p/10]
	shift := (uint32(p) % 10) * 3
	gpfselLock.Lock()
	sel.Set(sel.Get()&^(0x7<<shift) | fn<<shift)
	gpfselLock.Unlock()
}

// Set drives the pin high or low.
func (p Pin) Set(high bool) {
	if firmwarePins && p >= firmwarePinBase {
		state := uint32(0)
		if high {
			state = 1
		}
		buf := [8]uint32{8 * 4, 0, 0x00038041, 8, 0, uint32(p), state, 0}
		bcm.Mailbox0.Property(buf[:])
		return
	}
	if high {
		gpio.GPSET[p/32].Set(1 << (p % 32))
	} else {
		gpio.GPCLR[p/32].Set(1 << (p % 32))
	}
}

// Get returns the current level of the pin.
func (p Pin) Get() bool {
	if firmwarePins && p >= firmwarePinBase {
		buf := [8]uint32{8 * 4, 0, 0x00030041, 8, 0, uint32(p), 0, 0}
		bcm.Mailbox0.Property(buf[:])
		return buf[6] != 0
	}
	return gpio.GPLEV[p/32].HasBits(1 << (p % 32))
}
