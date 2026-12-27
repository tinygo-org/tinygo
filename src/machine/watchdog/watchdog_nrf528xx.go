//go:build nrf52840 || nrf52833

package watchdog

import "device/nrf"

const (
	// MaxTimeout in milliseconds (approx 36h)
	MaxTimeout = (0xffffffff * 1000) / 32768
)

// Configure the watchdog.
//
// This function should not be called after the watchdog is started and on
// some platforms attempting to reconfigure after starting the watchdog
// is explicitly forbidden / will not work.
func Configure(config Config) error {
	timeout := min(config.TimeoutMillis, MaxTimeout)

	// 32.768kHz counter
	crv := int32((int64(timeout) * 32768) / 1000)
	nrf.WDT.CRV.Set(uint32(crv))

	// One source
	nrf.WDT.RREN.Set(0x1)

	// Run during sleep
	nrf.WDT.CONFIG.Set(nrf.WDT_CONFIG_SLEEP_Run)

	return nil
}

// Start starts the watchdog.
func Start() error {
	nrf.WDT.TASKS_START.Set(nrf.WDT_TASKS_START_TASKS_START)
	return nil
}

// Update the watchdog, indicating that the app is healthy.
func Update() {
	// 0x6E524635 = magic value from datasheet
	nrf.WDT.RR[0].Set(0x6E524635)
}
