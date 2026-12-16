//go:build py32 && !py32_no_hsi_fs && !py32_hsi_fs_op && !py32f001cxx && !py32f002cxx && !py32f032xx

package runtime

import "device/py32"

const (
	py32HSITrimMask       = py32.RCC_ICSCR_HSI_TRIM_Msk
	py32HSIFrequencyMask  = py32.RCC_ICSCR_HSI_FS_Msk
	py32HSIFrequencyValue = py32.RCC_ICSCR_HSI_FS_Freq24MHz << py32.RCC_ICSCR_HSI_FS_Pos
)
