//go:build gc.conservative || gc.precise

package runtime

// heapRegion is a range of memory managed by the GC. All regions share one
// block numbering, so one metadata array covers them. Region i has the blocks
// base..base+n.
type heapRegion struct {
	start uintptr
	end   uintptr
	caps  uint32
	base  gcBlock
	n     gcBlock
}

// heapRegions holds the extra regions, then the primary region at
// primaryHeapRegion. Allocation tries the primary region first. The primary region is heapStart..heapEnd. It comes last so
// it can grow, and it holds the metadata. Only base and caps are used for it.
var heapRegions [numHeapRegions]heapRegion

// layoutHeapRegions rounds the extra regions to whole blocks and numbers their
// blocks. Each base is a multiple of blocksPerStateWord, so the state word and
// byte shortcuts of the sweep never reach below a region.
func layoutHeapRegions() {
	specs := extraHeapRegions()
	var base gcBlock
	for i := 0; i < primaryHeapRegion; i++ {
		r := &heapRegions[i]
		start := (specs[i].start + bytesPerBlock - 1) &^ (bytesPerBlock - 1)
		var n gcBlock
		if specs[i].end > start {
			n = gcBlock((specs[i].end - start) / bytesPerBlock)
		}
		r.caps = specs[i].caps
		r.start = start
		r.end = start + uintptr(n)*bytesPerBlock
		r.n = n
		r.base = base
		base = (base + n + blocksPerStateWord - 1) &^ (blocksPerStateWord - 1)
	}
	heapRegions[primaryHeapRegion].base = base
	heapRegions[primaryHeapRegion].caps = heapCapGeneral | primaryHeapCaps
}

// regionBase returns the first block of region i.
func regionBase(i int) gcBlock {
	if numHeapRegions == 1 {
		return 0
	}
	return heapRegions[i].base
}

// regionTop returns the block just past region i.
func regionTop(i int) gcBlock {
	if numHeapRegions == 1 || i == primaryHeapRegion {
		return endBlock
	}
	return heapRegions[i].base + heapRegions[i].n
}

// regionOfBlock returns the region that holds block b.
func regionOfBlock(b gcBlock) int {
	for i := 0; i < primaryHeapRegion; i++ {
		if b < heapRegions[i].base+heapRegions[i].n {
			return i
		}
	}
	return primaryHeapRegion
}

// heapRegionEligible reports whether region i may serve an allocation with
// the given caps. Caps 0 asks for ordinary memory.
func heapRegionEligible(i int, caps uint32) bool {
	if numHeapRegions == 1 {
		return heapCapsMatch(heapCapGeneral|primaryHeapCaps, caps)
	}
	return heapCapsMatch(heapRegions[i].caps, caps)
}

// heapCapsAvailable reports whether any heap region may serve an allocation
// with the given caps.
func heapCapsAvailable(caps uint32) bool {
	for i := 0; i < numHeapRegions; i++ {
		if heapRegionEligible(i, caps) {
			return true
		}
	}
	return false
}

// heapCapsOf returns the caps of the heap region that holds ptr, or 0 if ptr
// is not in a heap region.
func heapCapsOf(ptr uintptr) uint32 {
	for i := 0; i < primaryHeapRegion; i++ {
		if ptr >= heapRegions[i].start && ptr < heapRegions[i].end {
			return heapRegions[i].caps
		}
	}
	if ptr >= heapStart && ptr < uintptr(metadataStart) {
		return heapRegions[primaryHeapRegion].caps
	}
	return 0
}

// heapUsableSize returns the number of bytes available for heap objects.
func heapUsableSize() uintptr {
	size := uintptr(metadataStart) - heapStart
	for i := 0; i < primaryHeapRegion; i++ {
		size += heapRegions[i].end - heapRegions[i].start
	}
	return size
}

// heapBlockCount returns the number of blocks in all regions, without the
// unused block numbers between regions.
func heapBlockCount() gcBlock {
	n := endBlock - regionBase(primaryHeapRegion)
	for i := 0; i < primaryHeapRegion; i++ {
		n += heapRegions[i].n
	}
	return n
}

// heapSysSize returns the bytes of all regions, metadata included.
func heapSysSize() uintptr {
	size := heapEnd - heapStart
	for i := 0; i < primaryHeapRegion; i++ {
		size += heapRegions[i].end - heapRegions[i].start
	}
	return size
}
