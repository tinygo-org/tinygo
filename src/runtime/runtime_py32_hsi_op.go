//go:build py32 && py32_hsi_fs_op

package runtime

import "device/py32"

const (
	py32HSIFactoryAddress = 0x1fff1e10
	py32HSITrimMask       = py32.RCC_ICSCR_HSI_TRIMCR_Msk
	py32HSIFrequencyMask  = py32.RCC_ICSCR_HSI_FS_OP_Msk
	py32HSIFrequencyValue = 4 << py32.RCC_ICSCR_HSI_FS_OP_Pos
)
