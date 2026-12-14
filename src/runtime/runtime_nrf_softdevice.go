//go:build nrf && softdevice

package runtime

import (
	"device/arm"
	"device/nrf"
)

func waitForEvents() {
	// A plain wfe still consumes 500µA-1mA. sd_app_evt_wait enters low
	// power mode, but only while the SoftDevice is enabled.
	if nrf.IsSoftDeviceEnabled() {
		nrf.SDAppEvtWait()
	} else {
		// SoftDevice is disabled so we can sleep normally.
		arm.Asm("wfe")
	}
}
