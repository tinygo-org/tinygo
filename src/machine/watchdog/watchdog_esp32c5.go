//go:build esp32c5

package watchdog

import "device/esp"

// Config writes reach the watchdog clock domain only after this bit is set,
// see ESP-IDF hal/esp32c5/include/hal/mwdt_ll.h.
const wdtConfUpdate = esp.TIMG_WDTCONFIG0_WDT_CONF_UPDATE_EN

// MWDT1 uses the 48 MHz XTAL, clock select 0. This is MWDT_CLK_SRC_DEFAULT in
// ESP-IDF soc/esp32c5/include/soc/clk_tree_defs.h, PLL_F80M did not run it.
const wdtClockMHz = 48

func wdtClockInit() {
	esp.PCR.TIMERGROUP[1].SetCONF_CLK_EN(1)
	esp.PCR.TIMERGROUP[1].SetCONF_RST_EN(0)
	esp.PCR.TIMERGROUP[1].SetWDT_CLK_CONF_WDT_CLK_SEL(0)
	esp.PCR.TIMERGROUP[1].SetWDT_CLK_CONF_WDT_CLK_EN(1)
}
