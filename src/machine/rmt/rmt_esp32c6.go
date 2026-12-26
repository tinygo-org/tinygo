//go:build esp32c6

package rmt

const (
	cpuInterruptFromRMT = 12
	intrMap             = cpuInterruptFromRMT
)

// PLL_F80M is SCLK_SEL 1 on the C6 (IDF hal/esp32c6/include/hal/rmt_ll.h).
const clockSelPLL80M = 1

// RMT_SIG_OUT0 and 1 (IDF soc/esp32c6/include/soc/gpio_sig_map.h).
var signalOut = [...]uint32{71, 72}

func memPowerByPMU() {}
