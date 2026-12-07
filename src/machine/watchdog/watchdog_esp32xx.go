//go:build esp32 || esp32c3 || esp32c5 || esp32c6 || esp32s3

package watchdog

import "device/esp"

// The watchdog uses the timer group 1 watchdog (MWDT1). At reset the chip only enables
// the TIMG0 and RTC watchdogs, see ESP32 TRM v5.9 section 11.3.4.

const (
	// MaxTimeout in milliseconds (about 24.8 days).
	MaxTimeout = 0xffffffff / 2

	wdtWriteKey = 0x50D83AA1

	// The prescaler gives a 0.5 ms tick, the same as ESP-IDF.
	wdtPrescaler  = wdtClockMHz * 500
	wdtTicksPerMs = 2

	// Stage action 3 resets the main system, length 7 is a 3.2 µs pulse.
	// See ESP32 TRM v5.9 register 10.10 TIMGn_WDTCONFIG0_REG.
	wdtStageResetSystem = 3
	wdtResetLength      = 7
)

// Configure configures the watchdog.
//
// This function should not be called after the watchdog is started.
func Configure(config Config) error {
	ms := config.TimeoutMillis
	if ms > MaxTimeout {
		ms = MaxTimeout
	}

	wdtClockInit()

	esp.TIMG1.WDTWPROTECT.Set(wdtWriteKey)
	esp.TIMG1.WDTCONFIG0.Set(wdtResetLength<<esp.TIMG_WDTCONFIG0_WDT_SYS_RESET_LENGTH_Pos |
		wdtResetLength<<esp.TIMG_WDTCONFIG0_WDT_CPU_RESET_LENGTH_Pos)
	esp.TIMG1.WDTCONFIG1.Set(wdtPrescaler << esp.TIMG_WDTCONFIG1_WDT_CLK_PRESCALE_Pos)
	esp.TIMG1.WDTCONFIG2.Set(ms * wdtTicksPerMs)
	esp.TIMG1.WDTCONFIG0.SetBits(wdtConfUpdate)
	esp.TIMG1.WDTWPROTECT.Set(0)
	return nil
}

// Start starts the watchdog timer.
func Start() error {
	esp.TIMG1.WDTWPROTECT.Set(wdtWriteKey)
	esp.TIMG1.WDTFEED.Set(1)
	esp.TIMG1.SetWDTCONFIG0_WDT_STG0(wdtStageResetSystem)
	esp.TIMG1.SetWDTCONFIG0_WDT_EN(1)
	esp.TIMG1.WDTCONFIG0.SetBits(wdtConfUpdate)
	esp.TIMG1.WDTWPROTECT.Set(0)
	return nil
}

// Update updates the watchdog to indicate it is healthy.
func Update() {
	esp.TIMG1.WDTWPROTECT.Set(wdtWriteKey)
	esp.TIMG1.WDTFEED.Set(1)
	esp.TIMG1.WDTWPROTECT.Set(0)
}
