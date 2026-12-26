//go:build py32f001cxx

package runtime

import "device/py32"

// Puya PY107 FlashPrg.c defines a one-bit HSI frequency selector.
const (
	py32HSIFactoryAddress = 0x1fff0088
	py32HSITrimMask       = py32.RCC_ICSCR_HSI_ABS_TRIMCR_Msk | py32.RCC_ICSCR_HSI_TC_TRIMCR_Msk
	py32HSIFrequencyMask  = 1 << py32.RCC_ICSCR_HSI_FS_Pos
	py32HSIFrequencyValue = 1 << py32.RCC_ICSCR_HSI_FS_Pos
)
