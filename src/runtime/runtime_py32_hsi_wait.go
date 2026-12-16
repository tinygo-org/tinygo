//go:build py32 && (!py32_no_hsi_fs || py32f410xx)

package runtime

import "device/py32"

func waitForHSI() {
	for retries := uint32(1_000_000); retries != 0; retries-- {
		if py32.RCC.CR.HasBits(py32.RCC_CR_HSIRDY) {
			return
		}
	}
	panic("PY32: HSI not ready")
}
