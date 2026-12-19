//go:build (gc.conservative || gc.precise) && !heapregions && !gc.regionstest

package runtime

// The heap is the single range heapStart..heapEnd.
const numHeapRegions = 1

const primaryHeapCaps = 0

func initExtraHeapRegions() {}
