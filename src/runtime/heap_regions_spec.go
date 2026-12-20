//go:build gc.conservative || gc.precise || gc.leaking

package runtime

// heapRegionSpec describes an extra heap region of a target.
type heapRegionSpec struct {
	start uintptr
	end   uintptr
	caps  uint32
}

// Heap region caps. The values must match the caps in runtime/memory.
const (
	heapCapDMA      = 1 << 0
	heapCapRetained = 1 << 1
	heapCapFast     = 1 << 2
	heapCapNoCache  = 1 << 3
	heapCapExternal = 1 << 4
	heapCapGeneral  = 1 << 31 // serves ordinary allocations such as new
)

// primaryHeapRegion is the index of the region heapStart..heapEnd. It comes
// after the extra regions.
const primaryHeapRegion = numHeapRegions - 1

// heapCapsMatch reports whether a region with regionCaps may serve an
// allocation that asks for caps. Caps 0 asks for ordinary memory.
func heapCapsMatch(regionCaps, caps uint32) bool {
	if caps == 0 {
		return regionCaps&heapCapGeneral != 0
	}
	return regionCaps&caps == caps
}
