//go:build rp2040 || rp2350

package machine

import (
	"device/rp2"
)

// On some boards, the XOSC can take longer than usual to stabilize. On such
// boards, this is needed to avoid a hard fault on boot/reset. Refer to
// PICO_XOSC_STARTUP_DELAY_MULTIPLIER in the Pico SDK for additional details.
const XOSC_STARTUP_DELAY_MULTIPLIER = 64

type xoscType struct{ *rp2.XOSC_Type }

var xosc = xoscType{rp2.XOSC}

// init initializes the crystal oscillator system.
//
// This function will block until the crystal oscillator has stabilised.
func (osc xoscType) init() {
	// Assumes 1-15 MHz input
	if xoscFreq > 15 {
		panic("xosc frequency cannot be greater than 15MHz")
	}
	osc.CTRL.Set(rp2.XOSC_CTRL_FREQ_RANGE_1_15MHZ)

	// Set xosc startup delay
	delay := (((xoscFreq * MHz) / 1000) + 128) / 256 * XOSC_STARTUP_DELAY_MULTIPLIER
	osc.STARTUP.Set(uint32(delay))

	// Set the enable bit now that we have set freq range and startup delay
	osc.CTRL.SetBits(rp2.XOSC_CTRL_ENABLE_ENABLE << rp2.XOSC_CTRL_ENABLE_Pos)

	// Wait for xosc to be stable
	for !osc.STATUS.HasBits(rp2.XOSC_STATUS_STABLE) {
	}
}
