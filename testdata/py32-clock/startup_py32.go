//go:build py32 && !py32_no_hsi_fs

package main

import (
	"device/py32"
	"machine"
	"runtime/volatile"
	"unsafe"
)

func init() {
	var address uintptr
	trimMask := uint32(0x1fff)
	frequencyMask := uint32(0xe000)
	frequencyValue := uint32(4 << 13)
	cpuFrequency := uint32(24_000_000)

	switch py32.Device {
	case "PY32F002Axx", "PY32F003xx", "PY32F021xx", "PY32F030xx", "PY32F031xx",
		"PY32M020xx", "PY32M030xx", "PY32M031xx", "PY32MD310xx", "PY32MD320xx",
		"PY32MD410xx", "PY32MD420xx", "PY32MD430xx":
		address = 0x1fff0f10
	case "PY32F002Bxx", "PY32F002Xxx", "PY32F002Zxx", "PY32L020xx", "PY32M010xx", "PY32T020xx":
		address = 0x1fff0100
	case "PY32F040xx", "PY32F040Cxx", "PY32F040Exx", "PY32F040EPxx",
		"PY32F071xx", "PY32F071Cxx", "PY32F071Exx", "PY32F072xx", "PY32F072Cxx",
		"PY32F072Exx", "PY32M070xx", "PY32M070Cxx":
		address = 0x1fff3220
	case "PY32L090xx", "PY32T090xx", "PY32T092xx":
		address = 0x1fff1e10
	case "PY32F001Cxx":
		address = 0x1fff0088
		trimMask, frequencyMask, frequencyValue = 0xffff, 1<<16, 1<<16
	case "PY32F002Cxx":
		address = 0x1fff0108
		trimMask, frequencyMask, frequencyValue = 0xffff, 3<<16, 2<<16
	case "PY32F032xx":
		address = 0x1fff1100
		trimMask, frequencyMask, frequencyValue = 0xffff, 7<<16, 0
		cpuFrequency = 8_000_000
	default:
		panic("PY32: unknown HSI calibration layout")
	}

	calibration := (*volatile.Register32)(unsafe.Pointer(address)).Get()
	expected := calibration&trimMask | frequencyValue
	if py32.RCC.ICSCR.Get()&(trimMask|frequencyMask) != expected ||
		!py32.RCC.CR.HasBits(py32.RCC_CR_HSIRDY) ||
		machine.CPUFrequency() != cpuFrequency {
		panic("PY32: startup HSI calibration mismatch")
	}
	println("PY32 HSI calibration OK")
}
