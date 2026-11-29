//go:build rp2040 || rp2350

package watchdog

import "device/rp"

const (
	// MaxTimeout in milliseconds, approx 8.3s on RP2040 and 16.7s on RP2350.
	MaxTimeout = (rp.WATCHDOG_LOAD_LOAD_Msk / 1000) / xFactor

	// Reset everything apart from ROSC and XOSC. PROC1 is the top bit.
	resetMask = (rp.PSM_WDSEL_PROC1<<1 - 1) &^ (rp.PSM_WDSEL_ROSC | rp.PSM_WDSEL_XOSC)
)

// The value to reset the counter to on each Update.
var loadValue uint32

// Configure the watchdog.
//
// This function should not be called after the watchdog is started and on
// some platforms attempting to reconfigure after starting the watchdog
// is explicitly forbidden / will not work.
func Configure(config Config) error {
	loadValue = config.TimeoutMillis * 1000 * xFactor
	if loadValue > rp.WATCHDOG_LOAD_LOAD_Msk {
		loadValue = rp.WATCHDOG_LOAD_LOAD_Msk
	}

	rp.WATCHDOG.CTRL.ClearBits(rp.WATCHDOG_CTRL_ENABLE)

	rp.PSM.WDSEL.Set(resetMask)

	// Pause watchdog during debug
	rp.WATCHDOG.CTRL.SetBits(rp.WATCHDOG_CTRL_PAUSE_DBG0 | rp.WATCHDOG_CTRL_PAUSE_DBG1 | rp.WATCHDOG_CTRL_PAUSE_JTAG)

	// Load initial counter
	rp.WATCHDOG.LOAD.Set(loadValue)

	return nil
}

// Start starts the watchdog.
func Start() error {
	rp.WATCHDOG.CTRL.SetBits(rp.WATCHDOG_CTRL_ENABLE)
	return nil
}

// Update the watchdog, indicating that the app is healthy.
func Update() {
	rp.WATCHDOG.LOAD.Set(loadValue)
}
