//go:build py32l090xx || py32t090xx || py32t092xx

package watchdog

import "device/py32"

// These chips have LSION in the write protected backup domain.
func enableLSI() {
	py32.RCC.APBENR1.SetBits(py32.RCC_APBENR1_PWREN)
	py32.PWR.CR1.SetBits(py32.PWR_CR1_DBP)
	py32.RCC.BDCR.SetBits(py32.RCC_BDCR_LSION)
	for !py32.RCC.BDCR.HasBits(py32.RCC_BDCR_LSIRDY) {
	}
}
