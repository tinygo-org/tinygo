//go:build esp32c5

package rmt

import "device/esp"

const (
	cpuInterruptFromRMT = 16
	intrMap             = cpuInterruptFromRMT + esp.CLICExtIntrNumOffset
)

// PLL_F80M is SCLK_SEL 2 on the C5 (IDF hal/esp32c5/include/hal/rmt_ll.h).
const clockSelPLL80M = 2

// RMT_SIG_OUT0 and 1 (IDF soc/esp32c5/include/soc/gpio_sig_map.h).
var signalOut = [...]uint32{64, 65}

// The C5 keeps RMT RAM power in PCR (IDF rmt_ll_mem_power_by_pmu).
func memPowerByPMU() {
	esp.PCR.SetRMT_PD_CTRL_RMT_MEM_FORCE_PD(0)
	esp.PCR.SetRMT_PD_CTRL_RMT_MEM_FORCE_PU(0)
}
