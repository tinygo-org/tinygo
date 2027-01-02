// Hand created file. DO NOT DELETE.

//go:build rp2040 || rp2350

package rp

import "device/rp2"

// GPIOSetFunction connects a pin to a peripheral. It panics if the pin does not exist.
// The functions are in the RP2040 datasheet, section 2.19.2, and the RP2350 datasheet, section 9.4.
func GPIOSetFunction(pin uint8, function uint32) {
	rp2.GPIOSetFunction(pin, function)
}

// GPIOSetPulls enables or disables the pull-up and the pull-down of a pin. It panics if the pin does not exist.
func GPIOSetPulls(pin uint8, up, down bool) {
	rp2.GPIOSetPulls(pin, up, down)
}
