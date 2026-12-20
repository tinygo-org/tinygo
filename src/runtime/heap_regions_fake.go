//go:build (gc.conservative || gc.precise || gc.leaking) && gc.regionstest

package runtime

import "unsafe"

// Test layout for the multi region heap. Two extra regions come from one
// buffer, with a gap between them that the GC must never use. The second
// region does not serve ordinary allocations.
const numHeapRegions = 3

const primaryHeapCaps = 0

const (
	fakeRegionSize = 32 << 10
	fakeRegionGap  = 8 << 10
)

// fakeRegionBuf has no pointer type, so it is not a GC root.
var fakeRegionBuf [(2*fakeRegionSize + fakeRegionGap + 64) / 8]uint64

func extraHeapRegions() [numHeapRegions - 1]heapRegionSpec {
	start := uintptr(unsafe.Pointer(&fakeRegionBuf))
	second := start + fakeRegionSize + fakeRegionGap
	return [numHeapRegions - 1]heapRegionSpec{
		{start: start, end: start + fakeRegionSize, caps: heapCapGeneral | heapCapDMA},
		{start: second, end: second + fakeRegionSize, caps: heapCapDMA | heapCapRetained},
	}
}
