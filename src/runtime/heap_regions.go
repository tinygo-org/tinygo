//go:build gc.conservative || gc.precise

package runtime

// heapCapGeneral marks a region that serves ordinary allocations such as new.
const heapCapGeneral = 1 << 31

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
// primaryHeapRegion. The primary region is heapStart..heapEnd. It comes last so
// it can grow, and it holds the metadata. Only base and caps are used for it.
var heapRegions [numHeapRegions]heapRegion

const primaryHeapRegion = numHeapRegions - 1

// layoutHeapRegions rounds the extra regions to whole blocks and numbers their
// blocks. Each base is a multiple of blocksPerStateWord, so the state word and
// byte shortcuts of the sweep never reach below a region.
func layoutHeapRegions() {
	var base gcBlock
	for i := 0; i < primaryHeapRegion; i++ {
		r := &heapRegions[i]
		start := (r.start + bytesPerBlock - 1) &^ (bytesPerBlock - 1)
		var n gcBlock
		if r.end > start {
			n = gcBlock((r.end - start) / bytesPerBlock)
		}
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
	c := heapRegions[i].caps
	if caps == 0 {
		return c&heapCapGeneral != 0
	}
	return c&caps == caps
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
