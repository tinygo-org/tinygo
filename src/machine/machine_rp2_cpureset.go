//go:build rp2040 || rp2350

package machine

import (
	"device/rp2"
	"runtime/interrupt"
)

// Reset everything apart from ROSC and XOSC. PROC1 is the top bit.
const watchdogResetMask = (rp2.PSM_WDSEL_PROC1<<1 - 1) &^ (rp2.PSM_WDSEL_ROSC | rp2.PSM_WDSEL_XOSC)

// CPUReset performs a hard system reset using the watchdog.
//
// SYSRESETREQ resets only the processors and leaves USB in a bad state.
// This follows watchdog_reboot in pico-sdk hardware_watchdog/watchdog.c.
func CPUReset() {
	interrupt.Disable()
	rp2.WATCHDOG.CTRL.ClearBits(rp2.WATCHDOG_CTRL_ENABLE)

	rp2.PSM.WDSEL.Set(watchdogResetMask)

	// Clear the bootrom watchdog boot magic so it does a normal boot.
	rp2.WATCHDOG.SCRATCH[4].Set(0)

	rp2.WATCHDOG.CTRL.SetBits(rp2.WATCHDOG_CTRL_TRIGGER)
	for {
	}
}
