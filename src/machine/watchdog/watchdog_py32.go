//go:build py32

package watchdog

import "device/py32"

const (
	// MaxTimeout in milliseconds (26.2s), the limit at the fastest LSI clock.
	MaxTimeout = 0x1000 * 256 * 1000 / 40_000

	iwdgKeyEnable = 0x5555
	iwdgKeyReload = 0xaaaa
	iwdgKeyStart  = 0xcccc
	iwdgDiv256    = 6
)

// A target can set lsiFrequency in the int-globals field of its target JSON.
var lsiFrequency uint32 = 32_768

// The value to reset the counter to on each Update.
var reload uint32 = 0xfff

// Configure the watchdog.
//
// This function should not be called after the watchdog is started.
func Configure(config Config) error {
	timeout := min(config.TimeoutMillis, MaxTimeout)

	// The counter runs at LSI/256. Round up to the next count.
	reload = (timeout*lsiFrequency+256_000-1)/256_000 - 1
	return nil
}

// Start starts the watchdog.
func Start() error {
	// Unlike on STM32, starting the watchdog does not turn on LSI.
	// See PY32F030 reference manual V1.6 section 8.6.19.
	enableLSI()

	// The order is the same as in HAL_IWDG_Init of the Puya HAL.
	py32.IWDG.KR.Set(iwdgKeyStart)
	py32.IWDG.KR.Set(iwdgKeyEnable)
	py32.IWDG.PR.Set(iwdgDiv256)
	py32.IWDG.RLR.Set(reload)
	for py32.IWDG.SR.Get() != 0 {
	}
	Update()
	return nil
}

// Update the watchdog, indicating that the app is healthy.
func Update() {
	py32.IWDG.KR.Set(iwdgKeyReload)
}
