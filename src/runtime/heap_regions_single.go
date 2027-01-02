//go:build (gc.conservative || gc.precise || gc.leaking) && !heapregions && !gc.regionstest

package runtime

// The heap is the single range heapStart..heapEnd.
const numHeapRegions = 1

const primaryHeapCaps = 0

func extraHeapRegions() (r [numHeapRegions - 1]heapRegionSpec) {
	return
}
