//go:build rp2040 || rp2350

package watchdog

import "device/rp2"

const (
	// MaxTimeout in milliseconds, approx 8.3s on RP2040 and 16.7s on RP2350.
	MaxTimeout = (rp2.WATCHDOG_LOAD_LOAD_Msk / 1000) / xFactor

	// Reset everything apart from ROSC and XOSC. PROC1 is the top bit.
	resetMask = (rp2.PSM_WDSEL_PROC1<<1 - 1) &^ (rp2.PSM_WDSEL_ROSC | rp2.PSM_WDSEL_XOSC)
)

// The value to reset the counter to on each Update.
var loadValue uint32

func configure(timeoutMillis uint32) error {
	loadValue = timeoutMillis * 1000 * xFactor

	rp2.WATCHDOG.CTRL.ClearBits(rp2.WATCHDOG_CTRL_ENABLE)

	rp2.PSM.WDSEL.Set(resetMask)

	// Pause watchdog during debug
	rp2.WATCHDOG.CTRL.SetBits(rp2.WATCHDOG_CTRL_PAUSE_DBG0 | rp2.WATCHDOG_CTRL_PAUSE_DBG1 | rp2.WATCHDOG_CTRL_PAUSE_JTAG)

	// Load initial counter
	rp2.WATCHDOG.LOAD.Set(loadValue)

	return nil
}

// Start starts the watchdog.
func Start() error {
	rp2.WATCHDOG.CTRL.SetBits(rp2.WATCHDOG_CTRL_ENABLE)
	return nil
}

// Update the watchdog, indicating that the app is healthy.
func Update() {
	rp2.WATCHDOG.LOAD.Set(loadValue)
}
