//go:build py32f030xx

package runtime

import (
	"device/py32"
	"runtime/volatile"
	"unsafe"
)

func configureHSI() {
	// PY32F030 RM v1.3, sections 4.5.1 and 8.6.2: load the trim for 24 MHz.
	calibration := (*volatile.Register32)(unsafe.Pointer(uintptr(0x1fff0f10))).Get()
	const mask = py32.RCC_ICSCR_HSI_FS_Msk | py32.RCC_ICSCR_HSI_TRIM_Msk
	value := py32.RCC_ICSCR_HSI_FS_Freq24MHz<<py32.RCC_ICSCR_HSI_FS_Pos |
		calibration&py32.RCC_ICSCR_HSI_TRIM_Msk
	py32.RCC.ICSCR.ReplaceBits(value, mask, 0)
}
