//go:build (gc.conservative || gc.precise || gc.leaking) && heapregions && stm32h7

package runtime

import "unsafe"

// Heap regions of the STM32H743 and STM32H753. AXI SRAM is the primary region.
// DMA1 and DMA2 reach AXI SRAM, D2 SRAM and D3 SRAM, but not DTCM. BDMA only
// reaches D3 SRAM, which also keeps its contents in Stop mode. See the bus
// matrix and memory map in RM0433, chapter "Memory and bus architecture".
const numHeapRegions = 4

// heapCapBDMA is memory that BDMA can reach. The value must match
// machine.MemBDMA.
const heapCapBDMA = 1 << 16

const primaryHeapCaps = heapCapDMA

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
