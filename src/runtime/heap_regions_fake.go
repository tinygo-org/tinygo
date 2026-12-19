//go:build (gc.conservative || gc.precise) && gc.regionstest

package runtime

import "unsafe"

// Test layout for the multi region heap. Two extra regions come from one
// buffer, with a gap between them that the GC must never use.
const numHeapRegions = 3

const primaryHeapCaps = 0

const (
	fakeRegionSize = 32 << 10
	fakeRegionGap  = 8 << 10
)

// fakeRegionBuf has no pointer type, so it is not a GC root.
var fakeRegionBuf [(2*fakeRegionSize + fakeRegionGap + 64) / 8]uint64

func initExtraHeapRegions() {
	start := uintptr(unsafe.Pointer(&fakeRegionBuf))
	heapRegions[0] = heapRegion{start: start, end: start + fakeRegionSize, caps: heapCapGeneral}
	start += fakeRegionSize + fakeRegionGap
	heapRegions[1] = heapRegion{start: start, end: start + fakeRegionSize, caps: heapCapGeneral}
}
