//go:build !gc.conservative && !gc.precise && !gc.leaking

package runtime

import "unsafe"

// allocCaps is alloc for memory with the given caps. This GC has no heap
// regions, so it only serves caps 0.
func allocCaps(size uintptr, layout unsafe.Pointer, caps uint32) unsafe.Pointer {
	if caps != 0 {
		runtimeFatal("out of memory: this GC has no heap region with the requested caps")
	}
	return alloc(size, layout)
}

// heapCapsOf returns 0, because this GC has no heap regions.
func heapCapsOf(ptr uintptr) uint32 {
	return 0
}
