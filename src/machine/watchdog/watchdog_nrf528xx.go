//go:build nrf52840 || nrf52833

package watchdog

import "device/nrf"

const (
	// MaxTimeout in milliseconds (approx 36h)
	MaxTimeout = (0xffffffff * 1000) / 32768
)

func configure(timeoutMillis uint32) error {
	// 32.768kHz counter
	crv := int32((int64(timeoutMillis) * 32768) / 1000)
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
