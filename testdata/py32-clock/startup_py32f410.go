//go:build py32f410xx

package main

import (
	"device/py32"
	"machine"
	"runtime/volatile"
	"unsafe"
)

func init() {
	calibration := (*volatile.Register32)(unsafe.Pointer(uintptr(0x1fff1200))).Get()
	expected := calibration << py32.RCC_CR_HSITRIM_Pos & py32.RCC_CR_HSITRIM_Msk
	if py32.RCC.CR.Get()&(py32.RCC_CR_HSITRIM_Msk|py32.RCC_CR_HSIFS_Msk) != expected ||
		!py32.RCC.CR.HasBits(py32.RCC_CR_HSIRDY) ||
		machine.CPUFrequency() != 8_000_000 {
		panic("PY32F410: startup HSI calibration mismatch")
	}
	println("PY32 HSI calibration OK")
}
