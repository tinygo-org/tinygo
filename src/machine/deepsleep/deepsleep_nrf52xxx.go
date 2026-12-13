//go:build nrf52 || nrf52833 || nrf52840

package deepsleep

import (
	"device/arm"
	"device/nrf"
	"machine"
	"runtime/interrupt"
	"time"
	"unsafe"
)

// RetainedCount is the number of retained words. They are in RAM that is not
// zeroed at startup, and Sleep keeps that RAM powered in System OFF.
const RetainedCount = 4

//go:section .retained
var retained [RetainedCount]uint32

// WakeAfter returns ErrTimer for any duration but zero. System OFF has no
// timer wake, nRF52840 Product Specification v1.7 section 5.3.6.
func WakeAfter(d time.Duration) error {
	if d < 0 {
		return ErrDuration
	}
	if d > 0 {
		return ErrTimer
	}
	return nil
}

// WakeOnPin wakes the chip when pin is at level. Any GPIO can wake the chip,
// each with its own level.
func WakeOnPin(pin machine.Pin, level bool) error {
	if pin == machine.NoPin || int(pin) >= pinCount {
		return ErrPin
	}
	mode := machine.PinInputPullup
	sense := uint32(nrf.GPIO_PIN_CNF_SENSE_Low)
	if level {
		mode = machine.PinInputPulldown
		sense = nrf.GPIO_PIN_CNF_SENSE_High
	}
	pin.Configure(machine.PinConfig{Mode: mode})
	port, n := gpioPort(pin)
	cnf := &port.PIN_CNF[n]
	cnf.Set(cnf.Get()&^nrf.GPIO_PIN_CNF_SENSE_Msk | sense<<nrf.GPIO_PIN_CNF_SENSE_Pos)
	return nil
}

// Sleep enters System OFF, nRF52840 Product Specification v1.7 section 5.3.6.
// It also works with the SoftDevice enabled. A wake pin resets the chip. With a
// debugger attached the chip only emulates System OFF.
func Sleep() error {
	// An SVC with interrupts masked is a HardFault, so only mask them without the SoftDevice.
	sd := nrf.IsSoftDeviceEnabled()
	if !sd {
		interrupt.Disable()
	}

	// The words can cross a RAM section boundary, so retain the sections of both ends.
	for _, p := range [2]*uint32{&retained[0], &retained[RetainedCount-1]} {
		region, section := ramSection(uintptr(unsafe.Pointer(p)))
		retain := uint32(nrf.POWER_RAM_POWERSET_S0RETENTION) << section
		if sd {
			nrf.SDPowerRAMPowerSet(uint8(region), retain)
		} else {
			nrf.POWER.RAM[region].POWERSET.Set(retain)
		}
	}

	if sd {
		nrf.SDPowerSystemOff()
	} else {
		nrf.POWER.SYSTEMOFF.Set(nrf.POWER_SYSTEMOFF_SYSTEMOFF_Enter)
	}

	// System OFF starts after the write. A debugger keeps the CPU running.
	for {
		arm.Asm("wfe")
	}
}

// ramSection returns the RAM region and section that hold addr. RAM0 to RAM7
// have two 4 kB sections, RAM8 has 32 kB sections, nRF52840 PS v1.7 section 4.2.3.
func ramSection(addr uintptr) (uint32, uint32) {
	off := uint32(addr - 0x2000_0000)
	if off < 0x10000 {
		return off / 0x2000, off / 0x1000 % 2
	}
	return 8, (off - 0x10000) / 0x8000
}

// ReadRetained returns retained word i.
func ReadRetained(i int) uint32 {
	return retained[i]
}

// WriteRetained sets retained word i. The value survives deep sleep and
// reset, not power on.
func WriteRetained(i int, value uint32) {
	retained[i] = value
}
