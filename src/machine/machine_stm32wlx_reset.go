//go:build stm32wlx

package machine

import "device/stm32"

var standbyWake bool

// C1SBF is cleared only by power on or C1CSSF, RM0461 section 5.5.17, so
// clear it at start. A reset pin press in Standby sets it too, Table 46.
// RCC_CSR is latched here too, as only RMVF clears it, section 6.4.31.
func init() {
	ResetReasonRaw()
	standbyWake = stm32.PWR.EXTSCR.HasBits(stm32.PWR_EXTSCR_C1SBF)
	stm32.PWR.EXTSCR.Set(stm32.PWR_EXTSCR_C1CSSF)
}

func stm32StandbyWake() bool {
	return standbyWake
}
