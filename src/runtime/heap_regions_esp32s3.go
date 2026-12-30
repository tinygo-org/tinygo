//go:build (gc.conservative || gc.precise || gc.leaking) && heapregions && esp32s3

package runtime

import "unsafe"

// PSRAM is the primary region so the GC metadata stays there, see
// targets/esp32s3.ld. Internal SRAM is the extra region.
const numHeapRegions = 2

// primaryHeapCaps marks the primary PSRAM region as external memory. Ordinary
// allocations always get heapCapGeneral as well, see layoutHeapRegions.
const primaryHeapCaps = heapCapExternal

//go:extern _dram_heap_start
var _dram_heap_start [0]byte

//go:extern _dram_heap_end
var _dram_heap_end [0]byte

func extraHeapRegions() [numHeapRegions - 1]heapRegionSpec {
	return [numHeapRegions - 1]heapRegionSpec{
		// Internal SRAM after the .bss/.data/.iram shadow. DMA can reach it,
		// and it serves ordinary allocations when PSRAM is exhausted.
		{start: uintptr(unsafe.Pointer(&_dram_heap_start)), end: uintptr(unsafe.Pointer(&_dram_heap_end)), caps: heapCapGeneral | heapCapDMA},
	}
}
