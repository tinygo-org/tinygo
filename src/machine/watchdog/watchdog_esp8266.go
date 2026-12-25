//go:build esp8266

package watchdog

import "device/esp"

// A stage of the watchdog lasts 2^n * 0.8 ms, n up to 15. Configuration from
// esp_task_wdt_init in components/esp8266/source/task_wdt.c of ESP8266_RTOS_SDK.
const (
	maxExponent = 15

	// MaxTimeout in milliseconds, approx 26.2s.
	MaxTimeout = (1 << maxExponent) * 4 / 5

	feedValue = 0x73

	ctlResetLengthPos = 3
	ctlResetLength    = 7 << ctlResetLengthPos
	ctlModeMask       = 3 << 1
)

// Configure the watchdog. The timeout is rounded up to the next period the
// hardware supports.
func Configure(config Config) error {
	n := uint32(0)
	for n < maxExponent && (1<<n)*4/5 < config.TimeoutMillis {
		n++
	}

	esp.WDT.WDT_CTL.ClearBits(esp.WDT_WDT_CTL_ENABLE)
	esp.WDT.WDT_OP.Set(n)
	// The second stage resets the chip 1.6 ms after the first one ends.
	esp.WDT.WDT_OP_ND.Set(1)
	ctl := esp.WDT.WDT_CTL.Get() &^ (ctlModeMask | 7<<ctlResetLengthPos)
	esp.WDT.WDT_CTL.Set(ctl | ctlResetLength)
	return nil
}

// Start starts the watchdog.
func Start() error {
	Update()
	esp.WDT.WDT_CTL.SetBits(esp.WDT_WDT_CTL_ENABLE)
	return nil
}

// Update the watchdog, indicating that the app is healthy.
func Update() {
	esp.WDT.WDT_RST.Set(feedValue)
}
