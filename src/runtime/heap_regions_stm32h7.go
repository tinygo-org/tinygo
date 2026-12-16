//go:build (gc.conservative || gc.precise || gc.leaking) && heapregions && stm32h7

package runtime

import (
	"device/stm32"
	"unsafe"
)

// Heap regions of the STM32H743 and STM32H753. AXI SRAM is the primary region.
// DMA1 and DMA2 reach AXI SRAM, D2 SRAM and D3 SRAM, but not DTCM. BDMA only
// reaches D3 SRAM, which also keeps its contents in Stop mode. See the bus
// matrix and memory map in RM0433, chapter "Memory and bus architecture".
const numHeapRegions = 4

// heapCapBDMA is memory that BDMA can reach. The value must match
// machine.MemBDMA.
const heapCapBDMA = 1 << 16

const primaryHeapCaps = heapCapDMA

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

//go:extern _dtcm_heap_end
var _dtcm_heap_end [0]byte

//go:extern _d2_heap_end
var _d2_heap_end [0]byte

//go:extern _d3_heap_end
var _d3_heap_end [0]byte

func extraHeapRegions() [numHeapRegions - 1]heapRegionSpec {
	initExtraRAM()
	return [numHeapRegions - 1]heapRegionSpec{
		// DTCM has no wait states, but DMA1 and DMA2 cannot reach it.
		{start: uintptr(unsafe.Pointer(&_edtcm_bss)), end: uintptr(unsafe.Pointer(&_dtcm_heap_end)), caps: heapCapFast},
		{start: uintptr(unsafe.Pointer(&_ed2_bss)), end: uintptr(unsafe.Pointer(&_d2_heap_end)), caps: heapCapGeneral | heapCapDMA},
		// D3 SRAM is not cached, see initMPU. It is kept for BDMA and data
		// that must survive Stop mode, so new does not use it.
		{start: uintptr(unsafe.Pointer(&_ed3_bss)), end: uintptr(unsafe.Pointer(&_d3_heap_end)), caps: heapCapDMA | heapCapRetained | heapCapNoCache | heapCapBDMA},
	}
}

// initExtraRAM enables the D2 SRAM clocks and clears the .bss sections in
// DTCM, D2 SRAM and D3 SRAM. It runs before the heap and package init use
// them. See RCC_AHB2ENR in RM0433, chapter "Reset and Clock Control".
func initExtraRAM() {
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
