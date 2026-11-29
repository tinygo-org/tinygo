//go:build sam && atsamd21

package watchdog

import "device/sam"

const (
	// MaxTimeout in milliseconds (16s)
	MaxTimeout = (16384 * 1000) / 1024
)

// Configure the watchdog.
//
// This function should not be called after the watchdog is started and on
// some platforms attempting to reconfigure after starting the watchdog
// is explicitly forbidden / will not work.
func Configure(config Config) error {
	// Use OSCULP32K as source for Generic Clock Generator 8, divided by 32 to get 1.024kHz
	sam.GCLK.GENDIV.Set(sam.GCLK_CLKCTRL_GEN_GCLK8 | (32 << sam.GCLK_GENDIV_DIV_Pos))
	sam.GCLK.GENCTRL.Set(sam.GCLK_CLKCTRL_GEN_GCLK8 | (sam.GCLK_GENCTRL_SRC_OSCULP32K << sam.GCLK_GENCTRL_SRC_Pos) | sam.GCLK_GENCTRL_GENEN)
	for sam.GCLK.STATUS.HasBits(sam.GCLK_STATUS_SYNCBUSY) {
	}

	// Use GCLK8 for watchdog
	sam.GCLK.CLKCTRL.Set(sam.GCLK_CLKCTRL_ID_WDT | (sam.GCLK_CLKCTRL_GEN_GCLK8 << sam.GCLK_CLKCTRL_GEN_Pos) | sam.GCLK_CLKCTRL_CLKEN)

	// Power on the watchdog peripheral
	sam.PM.APBAMASK.SetBits(sam.PM_APBAMASK_WDT_)

	sam.WDT.CONFIG.Set(period(config.TimeoutMillis) << sam.WDT_CONFIG_PER_Pos)

	return nil
}

// Start starts the watchdog.
func Start() error {
	sam.WDT.CTRL.SetBits(sam.WDT_CTRL_ENABLE)
	return nil
}

// Update the watchdog, indicating that the app is healthy.
func Update() {
	sam.WDT.CLEAR.Set(sam.WDT_CLEAR_CLEAR_KEY)
}
