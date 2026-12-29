// Hand created file. DO NOT DELETE.

//go:build rp2040 || rp2350

package rp

import (
	"runtime/volatile"
	"unsafe"
)

// GPIOSetFunction connects a pin to a peripheral. It panics if the pin does not exist.
// The functions are in the RP2040 datasheet, section 2.19.2, and the RP2350 datasheet, section 9.4.
func GPIOSetFunction(pin uint8, function uint32) {
	pads := (*[numPins]volatile.Register32)(unsafe.Pointer(&PADS_BANK0.GPIO0))
	pads[pin].ReplaceBits(PADS_BANK0_GPIO0_IE, PADS_BANK0_GPIO0_IE|PADS_BANK0_GPIO0_OD, 0)

	// This also sets the overrides to zero, so that the peripheral controls the pin.
	io := (*[numPins]struct{ status, ctrl volatile.Register32 })(unsafe.Pointer(IO_BANK0))
	io[pin].ctrl.Set(function << IO_BANK0_GPIO0_CTRL_FUNCSEL_Pos)

	if padIsolation != 0 {
		pads[pin].ClearBits(padIsolation)
	}
}

// GPIOSetPulls enables or disables the pull-up and the pull-down of a pin. It panics if the pin does not exist.
func GPIOSetPulls(pin uint8, up, down bool) {
	var pulls uint32
	if up {
		pulls |= PADS_BANK0_GPIO0_PUE
	}
	if down {
		pulls |= PADS_BANK0_GPIO0_PDE
	}
	pads := (*[numPins]volatile.Register32)(unsafe.Pointer(&PADS_BANK0.GPIO0))
	pads[pin].ReplaceBits(pulls, PADS_BANK0_GPIO0_PUE|PADS_BANK0_GPIO0_PDE, 0)
}
