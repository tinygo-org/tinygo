//go:build py32f002cxx

package runtime

import "device/py32"

// Puya PY108 FlashPrg.c defines a two-bit HSI frequency selector.
const (
	py32HSIFactoryAddress = 0x1fff0108
	py32HSITrimMask       = py32.RCC_ICSCR_HSI_ABS_TRIMCR_Msk | py32.RCC_ICSCR_HSI_TC_TRIMCR_Msk
	py32HSIFrequencyMask  = 3 << py32.RCC_ICSCR_HSI_FS_Pos
	py32HSIFrequencyValue = 2 << py32.RCC_ICSCR_HSI_FS_Pos
)
