//go:build esp32c6

package watchdog

import "device/esp"

// Config writes reach the watchdog clock domain only after this bit is set,
// see ESP-IDF hal/esp32c6/include/hal/mwdt_ll.h.
const wdtConfUpdate = esp.TIMG_WDTCONFIG0_WDT_CONF_UPDATE_EN

const wdtClockMHz = 80

// MWDT1 uses PLL_F80M, clock select 1 in mwdt_ll_set_clock_source. The XTAL
// default would make every timeout twice as long.
func wdtClockInit() {
	esp.PCR.TIMERGROUP[1].SetCONF_CLK_EN(1)
	esp.PCR.TIMERGROUP[1].SetCONF_RST_EN(0)
	esp.PCR.TIMERGROUP[1].SetWDT_CLK_CONF_WDT_CLK_SEL(1)
	esp.PCR.TIMERGROUP[1].SetWDT_CLK_CONF_WDT_CLK_EN(1)
}
