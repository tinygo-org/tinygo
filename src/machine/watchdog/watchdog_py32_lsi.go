//go:build py32 && !py32l090xx && !py32t090xx && !py32t092xx

package watchdog

import "device/py32"

func enableLSI() {
	py32.RCC.CSR.SetBits(py32.RCC_CSR_LSION)
	for !py32.RCC.CSR.HasBits(py32.RCC_CSR_LSIRDY) {
	}
}
