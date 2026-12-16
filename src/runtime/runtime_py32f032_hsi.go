//go:build py32f032xx

package runtime

import "device/py32"

// PY32F032 datasheet section 2.4 specifies an 8 MHz HSI.
const (
	py32HSIFactoryAddress = 0x1fff1100
	py32HSITrimMask       = py32.RCC_ICSCR_HSI_ABS_TRIM_Msk | py32.RCC_ICSCR_HSI_TC_TRIM_Msk
	py32HSIFrequencyMask  = py32.RCC_ICSCR_HSI_FS_Msk
	py32HSIFrequencyValue = 0
)
