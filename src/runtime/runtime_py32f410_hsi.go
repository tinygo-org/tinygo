//go:build py32f410xx

package runtime

import (
	"device/py32"
	"runtime/volatile"
	"unsafe"
)

func configureHSI() {
	// Puya PY32F410 SystemInit selects 8 MHz and loads this factory trim.
	calibration := (*volatile.Register32)(unsafe.Pointer(uintptr(0x1fff1200))).Get()
	const mask = py32.RCC_CR_HSITRIM_Msk | py32.RCC_CR_HSIFS_Msk
	value := calibration << py32.RCC_CR_HSITRIM_Pos & py32.RCC_CR_HSITRIM_Msk
	py32.RCC.CR.ReplaceBits(value, mask, 0)
	waitForHSI()
}
