//go:build py32 && !py32_no_hsi_fs

package runtime

import (
	"device/py32"
	"runtime/volatile"
	"unsafe"
)

func configureHSI() {
	calibration := (*volatile.Register32)(unsafe.Pointer(uintptr(py32HSIFactoryAddress))).Get()
	const mask = py32HSITrimMask | py32HSIFrequencyMask
	value := calibration&py32HSITrimMask | py32HSIFrequencyValue
	py32.RCC.ICSCR.ReplaceBits(value, mask, 0)
	waitForHSI()
}
