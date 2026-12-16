//go:build stm32h7

package runtime

import (
	"device/stm32"
	"unsafe"
)

//go:extern _sdtcm_bss
var _sdtcm_bss [0]byte

//go:extern _edtcm_bss
var _edtcm_bss [0]byte

//go:extern _sd2_bss
var _sd2_bss [0]byte

//go:extern _ed2_bss
var _ed2_bss [0]byte

//go:extern _sd3_bss
var _sd3_bss [0]byte

//go:extern _ed3_bss
var _ed3_bss [0]byte

var extraRAMReady bool

// initExtraRAM enables the D2 SRAM clocks and clears the .bss sections in
// DTCM, D2 SRAM and D3 SRAM. It runs before the heap and package init use
// them, also without heap regions. See RCC_AHB2ENR in RM0433, chapter "Reset and Clock Control".
func initExtraRAM() {
	if extraRAMReady {
		return
	}
	extraRAMReady = true
	stm32.RCC.AHB2ENR.SetBits(stm32.RCC_AHB2ENR_SRAM1EN | stm32.RCC_AHB2ENR_SRAM2EN | stm32.RCC_AHB2ENR_SRAM3EN)
	// Read back, so the clocks are on before the first access.
	stm32.RCC.AHB2ENR.Get()

	clearSection(unsafe.Pointer(&_sdtcm_bss), unsafe.Pointer(&_edtcm_bss))
	clearSection(unsafe.Pointer(&_sd2_bss), unsafe.Pointer(&_ed2_bss))
	clearSection(unsafe.Pointer(&_sd3_bss), unsafe.Pointer(&_ed3_bss))
}

func clearSection(start, end unsafe.Pointer) {
	if uintptr(end) > uintptr(start) {
		memzero(start, uintptr(end)-uintptr(start))
	}
}
