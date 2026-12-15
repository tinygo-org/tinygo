//go:build py32f030xx

package main

import (
	"device/py32"
	"runtime/volatile"
	"unsafe"
)

func init() {
	calibration := (*volatile.Register32)(unsafe.Pointer(uintptr(0x1fff0f10))).Get()
	if py32.RCC.GetICSCR_HSI_FS() != py32.RCC_ICSCR_HSI_FS_Freq24MHz ||
		py32.RCC.GetICSCR_HSI_TRIM() != calibration&py32.RCC_ICSCR_HSI_TRIM_Msk {
		panic("PY32F030: startup HSI calibration mismatch")
	}
	println("PY32F030 HSI calibration OK")
}
