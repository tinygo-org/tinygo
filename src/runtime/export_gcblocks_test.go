//go:build gc.conservative || gc.precise

package runtime

import "unsafe"

// setBlockStatesEach is setBlockStates one block at a time, to compare against.
func setBlockStatesEach(start, end gcBlock, stateByte byte) {
	for b := start; b < end; b++ {
		b.free()
		b.setState(b.stateFromByte(stateByte))
	}
}

// withStateFillObject runs f on the blocks of a manually allocated object of
// total blocks, and frees the object after.
func withStateFillObject(total gcBlock, f func(first gcBlock)) {
	ptr := allocManual(uintptr(total)*bytesPerBlock - unsafe.Sizeof(objHeader{}))
	first := blockFromAddr(uintptr(ptr))
	last := first + total - 1

	gcLock.Lock()
	f(first)
	// Restore the states allocManual left, so free accepts the object.
	setBlockStatesEach(first, last, blockStateByteAllTails)
	last.free()
	last.setState(blockStateMark)
	gcLock.Unlock()
	free(ptr)
}

// GCStateFill clears and then sets the block states of a blocks long object
// the way free and alloc do, iters times. Each iteration does all four
// alignments of the object within its state bytes. If each is set, it writes
// one block at a time instead.
func GCStateFill(blocks int, each bool, iters int) {
	withStateFillObject(gcBlock(blocks+blocksPerStateByte-1), func(first gcBlock) {
		set := setBlockStates
		if each {
			set = setBlockStatesEach
		}
		for i := 0; i < iters; i++ {
			for start := first; start < first+blocksPerStateByte; start++ {
				head := start + gcBlock(blocks) - 1
				set(start, head+1, 0)
				set(start, head, blockStateByteAllTails)
				head.setState(blockStateHead)
			}
		}
	})
}

// GCCheckSetBlockStates checks setBlockStates against setBlockStatesEach for
// every alignment and length up to maxBlocks, and that it leaves the blocks
// around the range alone. For the first wrong block, it returns the alignment
// and length of the range and the block offset from its start, and ok false.
func GCCheckSetBlockStates(maxBlocks int) (align, n, block int, ok bool) {
	ok = true
	pad := gcBlock(2 * blocksPerStateByte)
	withStateFillObject(gcBlock(maxBlocks)+2*pad, func(first gcBlock) {
		for _, before := range []blockState{blockStateMark, blockStateFree} {
			for _, stateByte := range []byte{0, blockStateByteAllTails} {
				for start := first + pad; start < first+pad+blocksPerStateByte; start++ {
					for size := gcBlock(0); size <= gcBlock(maxBlocks); size++ {
						lo, hi := start-pad, start+size+pad
						setBlockStatesEach(lo, hi, 0)
						for b := lo; b < hi; b++ {
							b.setState(before)
						}
						setBlockStates(start, start+size, stateByte)
						for b := lo; b < hi; b++ {
							want := before
							if b >= start && b < start+size {
								want = b.stateFromByte(stateByte)
							}
							if b.state() != want && ok {
								align, n, block, ok = int(start%blocksPerStateByte), int(size), int(b-start), false
							}
						}
					}
				}
			}
		}
	})
	return
}

// GCHeapRegions returns the number of heap regions.
func GCHeapRegions() int {
	return numHeapRegions
}

// GCRegionCaps returns the caps of heap region i.
func GCRegionCaps(i int) uint32 {
	return heapRegions[i].caps
}

// GCRegionGeneral reports whether heap region i serves ordinary allocations.
func GCRegionGeneral(i int) bool {
	return heapRegionEligible(i, 0)
}

// GCLargestFree returns the size in bytes of the longest free range in heap
// region i.
func GCLargestFree(i int) uintptr {
	gcLock.Lock()
	defer gcLock.Unlock()
	finishSweep()
	var largest uintptr
	for r := freeRanges[i]; r != nil; r = r.nextLen {
		largest = r.len
	}
	return largest * bytesPerBlock
}

// GCRegionOf returns the heap region that holds p, or -1 if p is not on the heap.
func GCRegionOf(p unsafe.Pointer) int {
	gcLock.Lock()
	defer gcLock.Unlock()
	if !isOnHeap(uintptr(p)) {
		return -1
	}
	return regionOfBlock(blockFromAddr(uintptr(p)))
}

// GCCheckRegions checks that every free range lies in its heap region, that no
// region ends in a tail and that the block numbers between regions stay free.
// It returns an empty string if all of that holds.
func GCCheckRegions() string {
	gcLock.Lock()
	defer gcLock.Unlock()
	finishSweep()
	for i := 0; i < numHeapRegions; i++ {
		base, top := regionBase(i), regionTop(i)
		if base%blocksPerStateWord != 0 {
			return "region base is not a multiple of blocksPerStateWord"
		}
		if top > base && (top-1).state() == blockStateTail {
			return "region ends in a tail block"
		}
		freeCount := 0
		for b := base; b < top; b++ {
			if b.state() == blockStateFree {
				freeCount++
			}
		}
		rangeBlocks := 0
		for r := freeRanges[i]; r != nil; r = r.nextLen {
			rangeBlocks += int(r.len)
			if msg := checkFreeRange(i, unsafe.Pointer(r), r.len); msg != "" {
				return msg
			}
			for m := r.nextWithLen; m != nil; m = m.next {
				rangeBlocks += int(r.len)
				if msg := checkFreeRange(i, unsafe.Pointer(m), r.len); msg != "" {
					return msg
				}
			}
		}
		if rangeBlocks != freeCount {
			return "free ranges overlap or do not cover all free blocks"
		}
	}
	for i := 0; i < primaryHeapRegion; i++ {
		for b := regionTop(i); b < regionBase(i+1); b++ {
			if b.state() != blockStateFree {
				return "block between regions is in use"
			}
		}
	}
	return ""
}

func checkFreeRange(region int, p unsafe.Pointer, n uintptr) string {
	addr := uintptr(p)
	if !isOnHeap(addr) {
		return "free range is not on the heap"
	}
	first := blockFromAddr(addr)
	if first.address() != addr {
		return "free range does not start at a block"
	}
	if regionOfBlock(first) != region || first < regionBase(region) || first+gcBlock(n) > regionTop(region) {
		return "free range is outside its region"
	}
	for b := first; b < first+gcBlock(n); b++ {
		if b.state() != blockStateFree {
			return "free range holds a used block"
		}
	}
	return ""
}
