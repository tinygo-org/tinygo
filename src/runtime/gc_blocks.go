//go:build gc.conservative || gc.precise

package runtime

// This memory manager is a textbook mark/sweep implementation, heavily inspired
// by the MicroPython garbage collector.
//
// The memory manager internally uses blocks of 4 pointers big (see
// bytesPerBlock). Every allocation first rounds up to this size to align every
// block. It will first try to find a chain of blocks that is big enough to
// satisfy the allocation. If it finds one, it marks the last one as the "head"
// and the preceding ones (if any) as the "tail" (see below). If it cannot find
// any free space, it will perform a garbage collection cycle and try again. If
// it still cannot find any free space, it gives up.
//
// Every block has some metadata, which is stored at the end of the heap.
// The four states are "free", "head", "tail", and "mark". During normal
// operation, there are no marked blocks. Every allocated object ends with a
// "head" and is preceded by "tail" blocks. The reason for this distinction is
// that this way, the start and end of every object can be found easily.
//
// Metadata is stored in a special area at the end of the heap, in the area
// metadataStart..heapEnd. The actual blocks are stored in
// heapStart..metadataStart.
//
// More information:
// https://aykevl.nl/2020/09/gc-tinygo
// https://github.com/micropython/micropython/wiki/Memory-Manager
// https://github.com/micropython/micropython/blob/master/py/gc.c
// "The Garbage Collection Handbook" by Richard Jones, Antony Hosking, Eliot
// Moss.

import (
	"internal/abi"
	"internal/gclayout"
	"internal/task"
	"runtime/interrupt"
	"unsafe"
)

const gcDebug = false        // verbose tracing, includes gcStats
const gcStats = false        // one summary line per GC, heap growth and out of memory
const gcDebugVerbose = false // dump heap state after every collection
const needsStaticHeap = true

// Some globals + constants for the entire GC.

const (
	wordsPerBlock      = 4 // number of pointers in an allocated block
	bytesPerBlock      = wordsPerBlock * unsafe.Sizeof(heapStart)
	stateBits          = 2 // how many bits a block state takes (see blockState type)
	blocksPerStateByte = 8 / stateBits
)

var (
	metadataStart unsafe.Pointer             // pointer to the start of the heap metadata
	scanList      *objHeader                 // scanList is a singly linked list of heap objects that have been marked but not scanned
	freeRanges    [numHeapRegions]*freeRange // the free block ranges of each heap region
	endBlock      gcBlock                    // the block just past the end of the available space
	gcTotalAlloc  uint64                     // total number of bytes allocated
	gcMallocs     uint64                     // total number of allocations
	gcNumGC       uint32                     // total number of completed collection cycles
	gcLock        task.PMutex                // lock to avoid race conditions on multicore systems
)

// markedTaskQueue holds the tasks that runGC has already marked while scanning
// the runqueue. It is a package level variable because a local would have its
// address taken by Queue.Push, which makes it escape and allocate at -opt=0.
// The collector must never allocate. Every runGC caller holds gcLock, so a
// single shared queue is safe.
var markedTaskQueue task.Queue

// Provide some abstraction over heap blocks.

// blockState stores the four states in which a block can be.
// It holds 1 bit in each nibble.
// When stored into a state byte, each bit in a nibble corresponds to a different block.
// For blocks A-D, a state byte would be laid out as 0bDCBA_DCBA.
type blockState uint8

const (
	blockStateLow  blockState = 1
	blockStateHigh blockState = 1 << blocksPerStateByte

	blockStateFree blockState = 0
	blockStateHead blockState = blockStateLow
	blockStateTail blockState = blockStateHigh
	blockStateMark blockState = blockStateLow | blockStateHigh
	blockStateMask blockState = blockStateLow | blockStateHigh
)

// blockStateEach is a mask that can be used to extract a nibble from the block state.
const blockStateEach = 1<<blocksPerStateByte - 1

// The byte value of a block where every block is a 'tail' block.
const blockStateByteAllTails = byte(blockStateTail) * blockStateEach

// stateByteHasMark reports whether any block in a state byte is marked, that
// is, has both its head and its tail bit set.
func stateByteHasMark(stateByte byte) bool {
	return stateByte&(stateByte>>blocksPerStateByte) != 0
}

// A state word is a pointer-sized group of state bytes, read with one load.
const (
	stateWordBytes      = unsafe.Sizeof(uintptr(0))
	blocksPerStateWord  = gcBlock(blocksPerStateByte * stateWordBytes)
	stateWordLowNibbles = ^uintptr(0) / 0xff * blockStateEach
	stateWordAllTails   = ^uintptr(0) / 0xff * uintptr(blockStateByteAllTails)
)

// stateWordHasMark reports whether any block in a state word is marked.
func stateWordHasMark(w uintptr) bool {
	return w&(w>>blocksPerStateByte)&stateWordLowNibbles != 0
}

// stateWordBelow returns the state word that holds the blocksPerStateWord
// blocks just below block b, or nil if those blocks do not fill an aligned
// word.
func stateWordBelow(b gcBlock) *uintptr {
	if stateWordBytes < 4 {
		return nil
	}
	if b < blocksPerStateWord || b%blocksPerStateByte != 0 {
		return nil
	}
	end := uintptr(metadataStart) + uintptr(b)/blocksPerStateByte
	if end%stateWordBytes != 0 {
		return nil
	}
	return (*uintptr)(unsafe.Pointer(end - stateWordBytes))
}

// freeStatesBelow frees the blocks just below block b if they hold no marked
// block, a state word or a state byte at a time. It returns how many blocks it
// freed, or 0 if it could not take a whole word or byte. It stays at or above
// block base.
func freeStatesBelow(b, base gcBlock) gcBlock {
	if b >= base+blocksPerStateWord {
		if w := stateWordBelow(b); w != nil && !stateWordHasMark(*w) {
			memProfileFreeBelow(b, blocksPerStateWord)
			*w = 0
			return blocksPerStateWord
		}
	}
	if b%blocksPerStateByte == 0 && b >= base+blocksPerStateByte {
		p := (*uint8)(unsafe.Add(metadataStart, (b-1)/blocksPerStateByte))
		if !stateByteHasMark(*p) {
			memProfileFreeBelow(b, blocksPerStateByte)
			*p = 0
			return blocksPerStateByte
		}
	}
	return 0
}

// memProfileFreeBelow records the free of sampled objects in the n blocks
// below b.
func memProfileFreeBelow(b, n gcBlock) {
	if memProfileEnabled && memProfileLive != 0 {
		for i := b - n; i < b; i++ {
			if memProfileSampled(i) && i.state() == blockStateHead {
				memProfileFree(i)
			}
		}
	}
}

// String returns a human-readable version of the block state, for debugging.
func (s blockState) String() string {
	switch s {
	case blockStateFree:
		return "free"
	case blockStateHead:
		return "head"
	case blockStateTail:
		return "tail"
	case blockStateMark:
		return "mark"
	default:
		// must never happen
		return "!err"
	}
}

// The block number in the pool.
type gcBlock uintptr

// blockFromAddr returns a block given an address somewhere in the heap (which
// might not be heap-aligned).
func blockFromAddr(addr uintptr) gcBlock {
	var base gcBlock
	if numHeapRegions > 1 {
		for i := 0; i < primaryHeapRegion; i++ {
			r := &heapRegions[i]
			if addr >= r.start && addr < r.end {
				return r.base + gcBlock((addr-r.start)/bytesPerBlock)
			}
		}
		base = heapRegions[primaryHeapRegion].base
	}
	if gcAsserts && (addr < heapStart || addr >= uintptr(metadataStart)) {
		runtimeFatal("gc: trying to get block from invalid address")
	}
	return base + gcBlock((addr-heapStart)/bytesPerBlock)
}

// Return a pointer to the start of the allocated object.
func (b gcBlock) pointer() unsafe.Pointer {
	return unsafe.Pointer(b.address())
}

// Return the address of the start of the allocated object.
func (b gcBlock) address() uintptr {
	if numHeapRegions > 1 {
		for i := 0; i < primaryHeapRegion; i++ {
			r := &heapRegions[i]
			if b < r.base+r.n {
				return r.start + uintptr(b-r.base)*bytesPerBlock
			}
		}
		b -= heapRegions[primaryHeapRegion].base
	}
	addr := heapStart + uintptr(b)*bytesPerBlock
	if gcAsserts && addr > uintptr(metadataStart) {
		runtimeFatal("gc: block pointing inside metadata")
	}
	return addr
}

// findHead returns the head (last block) of an object, assuming the block
// points to an allocated object. It returns the same block if this block
// already points to the head.
func (b gcBlock) findHead() gcBlock {
	for {
		// Optimization: check whether the current block state byte (which
		// contains the state of multiple blocks) is composed entirely of tail
		// blocks. If so, we can skip back to the last block in the previous
		// state byte.
		// This optimization speeds up findHead for pointers that point into a
		// large allocation.
		stateByte := b.stateByte()
		if stateByte == blockStateByteAllTails {
			b += blocksPerStateByte - (b % blocksPerStateByte)
			continue
		}

		// Check whether we've found a non-tail block, which means we found the
		// head.
		state := b.stateFromByte(stateByte)
		if state != blockStateTail {
			break
		}
		b++
	}
	if gcAsserts {
		if b.state() != blockStateHead && b.state() != blockStateMark {
			runtimeFatal("gc: found tail without head")
		}
	}
	return b
}

// findStart returns the first block of the object whose head is b. Like
// findHead, it skips a whole state word or byte of tails at a time.
func (b gcBlock) findStart() gcBlock {
	start, _ := b.findStartSteps()
	return start
}

// findStartSteps is findStart, and also returns the number of steps it took,
// for the lazy sweep budget.
func (b gcBlock) findStartSteps() (gcBlock, uintptr) {
	var steps uintptr
	for b > 0 {
		steps++
		if w := stateWordBelow(b); w != nil && *w == stateWordAllTails {
			b -= blocksPerStateWord
			continue
		}
		prev := b - 1
		if prev%blocksPerStateByte == blocksPerStateByte-1 && prev.stateByte() == blockStateByteAllTails {
			b -= blocksPerStateByte
			continue
		}
		if prev.state() != blockStateTail {
			break
		}
		b--
	}
	return b, steps
}

func (b gcBlock) stateByte() byte {
	return *(*uint8)(unsafe.Add(metadataStart, b/blocksPerStateByte))
}

// Return the block state given a state byte. The state byte must have been
// obtained using b.stateByte(), otherwise the result is incorrect.
func (b gcBlock) stateFromByte(stateByte byte) blockState {
	return blockState(stateByte>>(b%blocksPerStateByte)) & blockStateMask
}

// State returns the current block state.
func (b gcBlock) state() blockState {
	return b.stateFromByte(b.stateByte())
}

// setState sets the current block to the given state, which must contain more
// bits than the current state. Allowed transitions: from free to any state and
// from head to mark.
func (b gcBlock) setState(newState blockState) {
	stateBytePtr := (*uint8)(unsafe.Add(metadataStart, b/blocksPerStateByte))
	*stateBytePtr |= uint8(newState << (b % blocksPerStateByte))
	if gcAsserts && b.state() != newState {
		runtimeFatal("gc: setState() was not successful")
	}
}

// setBlockStates sets the blocks from start to end (exclusive) to the state
// repeated in stateByte: 0 frees them, blockStateByteAllTails makes them tails.
func setBlockStates(start, end gcBlock, stateByte byte) {
	if start >= end {
		return
	}
	first := uintptr(start / blocksPerStateByte)
	last := uintptr((end - 1) / blocksPerStateByte)
	// The blocks of the first and last state bytes that are in the range.
	firstMask := byte(blockStateEach<<(start%blocksPerStateByte)) & blockStateEach
	lastMask := byte(blockStateEach >> (blocksPerStateByte - 1 - (end-1)%blocksPerStateByte))
	if first == last {
		firstMask &= lastMask
	}
	setStateBits(first, firstMask, stateByte)
	if first == last {
		return
	}
	for i := first + 1; i < last; i++ {
		*(*uint8)(unsafe.Add(metadataStart, i)) = stateByte
	}
	setStateBits(last, lastMask, stateByte)
}

// setStateBits sets the blocks in mask of state byte i to the state repeated
// in stateByte.
func setStateBits(i uintptr, mask, stateByte byte) {
	mask |= mask << blocksPerStateByte
	p := (*uint8)(unsafe.Add(metadataStart, i))
	*p = *p&^mask | stateByte&mask
}

// unmark changes the state of b from blockStateMark to blockStateHead.
func (b gcBlock) unmark() {
	if gcAsserts && b.state() != blockStateMark {
		runtimeFatal("gc: block not marked")
	}
	stateBytePtr := (*uint8)(unsafe.Add(metadataStart, b/blocksPerStateByte))
	*stateBytePtr ^= uint8(blockStateMark^blockStateHead) << (b % blocksPerStateByte)
}

// free changes the state of b to blockStateFree.
func (b gcBlock) free() {
	stateBytePtr := (*uint8)(unsafe.Add(metadataStart, b/blocksPerStateByte))
	*stateBytePtr &^= uint8(blockStateMask) << (b % blocksPerStateByte)
}

// objHeader is a structure appended to every heap object to hold metadata.
type objHeader struct {
	// next links the GC scan list. Manual allocations remain permanently marked
	// and use the otherwise invalid value 1 as an until-free marker.
	next uintptr

	// layout holds the layout bitmap used to find pointers in the object.
	layout gcLayout
}

// freeRange is a node on the outer list of range lengths.
// The free ranges are structured as two nested singly-linked lists:
// - The outer level (freeRange) has one entry for each unique range length.
// - The inner level (freeRangeMore) has one entry for each additional range of the same length.
// This two-level structure ensures that insertion/removal times are proportional to the requested length.
type freeRange struct {
	// len is the length of this free range.
	len uintptr

	// nextLen is the next longer free range.
	nextLen *freeRange

	// nextWithLen is the next free range with this length.
	nextWithLen *freeRangeMore
}

// freeRangeMore is a node on the inner list of equal-length ranges.
type freeRangeMore struct {
	next *freeRangeMore
}

// insertFreeRange inserts a range of len blocks starting at ptr into the free
// list of the given heap region.
func insertFreeRange(region int, ptr unsafe.Pointer, len uintptr) {
	if gcAsserts && len == 0 {
		runtimeFatal("gc: insert 0-length free range")
	}

	// Find the insertion point by length.
	// Skip until the next range is at least the target length.
	insDst := &freeRanges[region]
	for *insDst != nil && (*insDst).len < len {
		insDst = &(*insDst).nextLen
	}

	// Create the new free range.
	next := *insDst
	if next != nil && next.len == len {
		// Insert into the list with this length.
		newRange := (*freeRangeMore)(ptr)
		newRange.next = next.nextWithLen
		next.nextWithLen = newRange
	} else {
		// Insert into the list of lengths.
		newRange := (*freeRange)(ptr)
		*newRange = freeRange{
			len:         len,
			nextLen:     next,
			nextWithLen: nil,
		}
		*insDst = newRange
	}
}

// popFreeRange removes a range of len blocks from the free list of the given
// heap region. It returns nil if there are no sufficiently long ranges.
func popFreeRange(region int, len uintptr) unsafe.Pointer {
	if gcAsserts && len == 0 {
		runtimeFatal("gc: pop 0-length free range")
	}

	// Find the removal point by length.
	// Skip until the next range is at least the target length.
	remDst := &freeRanges[region]
	for *remDst != nil && (*remDst).len < len {
		remDst = &(*remDst).nextLen
	}

	rangeWithLength := *remDst
	if rangeWithLength == nil {
		// No ranges are long enough.
		return nil
	}
	removedLen := rangeWithLength.len

	// Remove the range.
	var ptr unsafe.Pointer
	if nextWithLen := rangeWithLength.nextWithLen; nextWithLen != nil {
		// Remove from the list with this length.
		rangeWithLength.nextWithLen = nextWithLen.next
		ptr = unsafe.Pointer(nextWithLen)
	} else {
		// Remove from the list of lengths.
		*remDst = rangeWithLength.nextLen
		ptr = unsafe.Pointer(rangeWithLength)
	}

	if removedLen > len {
		leftover := unsafe.Add(ptr, len*bytesPerBlock)
		leftoverLen := removedLen - len
		if leftoverLen >= len {
			// Ranges before remDst are shorter than len and the one at remDst is
			// longer than leftoverLen, so the leftover goes right here.
			if gcAsserts && *remDst != nil && (*remDst).len <= leftoverLen {
				runtimeFatal("gc: leftover range out of order")
			}
			newRange := (*freeRange)(leftover)
			*newRange = freeRange{
				len:         leftoverLen,
				nextLen:     *remDst,
				nextWithLen: nil,
			}
			*remDst = newRange
		} else {
			insertFreeRange(region, leftover, leftoverLen)
		}
	}
	return ptr
}

// popEligibleFreeRange removes a range of len blocks from a heap region that
// has the caps. It tries the primary region first, then the extra regions in
// table order.
func popEligibleFreeRange(len uintptr, caps uint32) unsafe.Pointer {
	if heapRegionEligible(primaryHeapRegion, caps) {
		if ptr := popFreeRange(primaryHeapRegion, len); ptr != nil {
			return ptr
		}
	}
	for i := 0; i < primaryHeapRegion; i++ {
		if heapRegionEligible(i, caps) {
			if ptr := popFreeRange(i, len); ptr != nil {
				return ptr
			}
		}
	}
	return nil
}

func isOnHeap(ptr uintptr) bool {
	if numHeapRegions > 1 {
		for i := 0; i < primaryHeapRegion; i++ {
			if ptr >= heapRegions[i].start && ptr < heapRegions[i].end {
				return true
			}
		}
	}
	return ptr >= heapStart && ptr < uintptr(metadataStart)
}

// isBlockStart reports whether the heap address addr is the start of a block.
func isBlockStart(addr uintptr) bool {
	if numHeapRegions == 1 {
		return (addr-heapStart)%bytesPerBlock == 0
	}
	return blockFromAddr(addr).address() == addr
}

// Initialize the memory allocator.
// No memory may be allocated before this is called. That means the runtime and
// any packages the runtime depends upon may not allocate memory during package
// initialization.
func initHeap() {
	checkExtraHeapRegions()
	layoutHeapRegions()
	calculateHeapAddresses()

	// Set all block states to 'free'.
	metadataSize := heapEnd - uintptr(metadataStart)
	memzero(unsafe.Pointer(metadataStart), metadataSize)

	// Create the initial free ranges.
	for i := 0; i < primaryHeapRegion; i++ {
		if heapRegions[i].n > 0 {
			insertFreeRange(i, unsafe.Pointer(heapRegions[i].start), uintptr(heapRegions[i].n))
		}
	}
	if base := regionBase(primaryHeapRegion); endBlock > base {
		r := (*freeRange)(unsafe.Pointer(heapStart))
		*r = freeRange{len: uintptr(endBlock - base)}
		freeRanges[primaryHeapRegion] = r
	}
}

// setHeapEnd is called to expand the heap. The heap can only grow, not shrink.
// Also, the heap should grow substantially each time otherwise growing the heap
// will be expensive. The caller holds gcLock, except on unicore targets where
// it is a no-op.
func setHeapEnd(newHeapEnd uintptr) {
	if gcAsserts && newHeapEnd <= heapEnd {
		// Printing the message can allocate, so do not hold the lock.
		gcLock.Unlock()
		runtimeFatal("gc: setHeapEnd didn't grow the heap")
	}

	// Save some old variables we need later.
	oldMetadataStart := metadataStart
	oldMetadataSize := heapEnd - uintptr(metadataStart)

	// Increase the heap. After setting the new heapEnd, calculateHeapAddresses
	// will update metadataStart and the memcpy will copy the metadata to the
	// new location.
	// The new metadata will be bigger than the old metadata, but a simple
	// memcpy is fine as it only copies the old metadata and the new memory will
	// have been zero initialized.
	heapEnd = newHeapEnd
	oldEndBlock := endBlock
	calculateHeapAddresses()
	memcpy(metadataStart, oldMetadataStart, oldMetadataSize)

	// Note: the memcpy above assumes the heap grows enough so that the new
	// metadata does not overlap the old metadata. If that isn't true, memmove
	// should be used to avoid corruption.
	// This assert checks whether that's true.
	if gcAsserts && uintptr(metadataStart) < uintptr(oldMetadataStart)+oldMetadataSize {
		gcLock.Unlock()
		runtimeFatal("gc: heap did not grow enough at once")
	}

	// Insert the new free range. This range will be separate from any previous
	// free space at the end of the heap. This may result in more heap growth
	// than strictly necessary when an allocation requests more memory than the
	// previous heap size. Otherwise this will only result in slightly more
	// memory fragmentation than necessary. We cannot easily remove the old
	// range and adding a special free-list rebuild function for this edge case
	// would not be worthwhile in terms of binary size or code maintenance.
	insertFreeRange(primaryHeapRegion, oldEndBlock.pointer(), uintptr(endBlock-oldEndBlock))
}

// calculateHeapAddresses initializes variables such as metadataStart and
// numBlock based on heapStart and heapEnd.
//
// This function can be called again when the heap size increases. The caller is
// responsible for copying the metadata to the new location.
func calculateHeapAddresses() {
	// The metadata also covers the blocks of the extra regions, which come
	// before the primary region in the block numbering.
	base := regionBase(primaryHeapRegion)
	totalSize := heapEnd - heapStart + uintptr(base)*bytesPerBlock

	// Allocate some memory to keep 2 bits of information about every block.
	metadataSize := (totalSize + blocksPerStateByte*bytesPerBlock) / (1 + blocksPerStateByte*bytesPerBlock)
	metadataStart = unsafe.Pointer(heapEnd - metadataSize)
	if numHeapRegions > 1 && uintptr(metadataStart) < heapStart {
		runtimeFatal("gc: primary heap region too small for the metadata")
	}

	// Use the rest of the available memory as heap.
	numBlocks := (uintptr(metadataStart) - heapStart) / bytesPerBlock
	endBlock = base + gcBlock(numBlocks)
	if gcDebug {
		for i := 0; i < primaryHeapRegion; i++ {
			println("region:           ", heapRegions[i].start, heapRegions[i].end, uint(heapRegions[i].n))
		}
		println("heapStart:        ", heapStart)
		println("heapEnd:          ", heapEnd)
		println("total size:       ", totalSize)
		println("metadata size:    ", metadataSize)
		println("metadataStart:    ", metadataStart)
		println("# of blocks:      ", numBlocks)
		println("# of block states:", metadataSize*blocksPerStateByte)
	}
	if gcAsserts && metadataSize*blocksPerStateByte < uintptr(endBlock) {
		// sanity check
		runtimeFatal("gc: metadata array is too small")
	}
}

// alloc tries to find some free space on the heap, possibly doing a garbage
// collection cycle if needed. If no space is free, it panics.
//
//go:noinline
func alloc(size uintptr, layout unsafe.Pointer) unsafe.Pointer {
	pointer, sampled := allocBlocks(size, layout, 0)
	if sampled {
		// The stack walk in memProfileAlloc relies on this direct call.
		memProfileAlloc(pointer, size)
	}
	return pointer
}

// allocCaps is alloc for the heap regions that have the given caps. The
// compiler calls it for runtime/memory.New and runtime/memory.MakeSlice.
//
//go:noinline
func allocCaps(size uintptr, layout unsafe.Pointer, caps uint32) unsafe.Pointer {
	pointer, sampled := allocBlocks(size, layout, caps)
	if sampled {
		// The stack walk in memProfileAlloc relies on this direct call.
		memProfileAlloc(pointer, size)
	}
	return pointer
}

// allocBlocks allocates size bytes in a heap region with the caps. It also
// reports whether the memory profiler samples this allocation.
func allocBlocks(size uintptr, layout unsafe.Pointer, caps uint32) (unsafe.Pointer, bool) {
	if caps != 0 && !heapCapsAvailable(caps) {
		runtimeFatal("out of memory: no heap region with the requested caps")
	}
	if size == 0 {
		return alloc_zero(size, layout), false
	}

	if interrupt.In() {
		runtimeFatal("heap alloc in interrupt")
	}

	// Round the size up to a multiple of blocks, adding space for the header.
	rawSize := size
	size += unsafe.Sizeof(objHeader{})
	size += bytesPerBlock - 1
	if size < rawSize {
		// The size overflowed.
		runtimeFatal("out of memory")
	}
	neededBlocks := size / bytesPerBlock
	size = neededBlocks * bytesPerBlock

	// Make sure there are no concurrent allocations. The heap is not currently
	// designed for concurrent alloc/GC.
	gcLock.Lock()

	// Update the total allocation counters.
	gcTotalAlloc += uint64(rawSize)
	gcMallocs++
	sampled := memProfileEnabled && layout != memProfileTableLayout && memProfileCount(rawSize)

	// Acquire a range of free blocks.
	var ranGC bool
	var grewHeap bool
	var pointer unsafe.Pointer
	for {
		pointer = popEligibleFreeRange(neededBlocks, caps)
		if pointer != nil {
			break
		}
		if lazySweep && sweepActive {
			if heapRegionEligible(sweepRegion, caps) {
				pointer = allocPendingRun(neededBlocks)
				if pointer != nil {
					break
				}
			}
			var t0 int64
			if gcPauseStats {
				t0 = nanotime()
			}
			sweepSome(sweepStep(neededBlocks))
			if gcPauseStats {
				sweepSomeCalls++
				pauseRecord(&sweepSomeHist, &sweepSomeMax, nanotime()-t0)
			}
			continue
		}

		if !ranGC && gcInhibit == 0 {
			// Run the collector and try again.
			freeBytes := runGC()
			ranGC = true
			heapSize := heapUsableSize()
			if lazySweep {
				sweepGrowCheck = true
			} else if freeBytes < heapSize/2 {
				// Keep at least half the heap free, so a program can allocate
				// about as much as its live data between collections.
				if growHeap() && (gcStats || gcDebug) {
					print("gc: grew heap=", uint(heapEnd-heapStart), "\n")
				}
			}
			continue
		}

		if gcDebug && !grewHeap {
			println("grow heap for request:", uint(neededBlocks))
		}
		if gcDebugVerbose && !grewHeap {
			freeRangeStats(true)
		}
		if heapRegionEligible(primaryHeapRegion, caps) && growHeap() {
			grewHeap = true
			if gcStats || gcDebug {
				print("gc: grew heap=", uint(heapEnd-heapStart), "\n")
			}
			continue
		}

		// Unfortunately the heap could not be increased. This
		// happens on baremetal systems for example (where all
		// available RAM has already been dedicated to the heap).
		if gcStats || gcDebug {
			free, largest := freeRangeStats(false)
			print("gc: oom need=", uint(neededBlocks), " free=", uint(free), " largest=", uint(largest), "\n")
		}
		// Printing the message can allocate, so do not hold the lock.
		gcLock.Unlock()
		runtimeFatal("out of memory")
	}

	// Set the block states.
	block := blockFromAddr(uintptr(pointer))
	head := block + gcBlock(neededBlocks) - 1
	setBlockStates(block, head, blockStateByteAllTails)
	head.setState(blockStateHead)

	// Create the object header.
	size -= unsafe.Sizeof(objHeader{})
	header := (*objHeader)(unsafe.Add(pointer, size))
	header.next = 0
	header.layout = parseGCLayout(layout)

	// We've claimed this allocation, now we can unlock the heap.
	gcLock.Unlock()

	// If the GC above queued any finalizers, run them now that gcLock is free.
	if finalizersQueued {
		finalizersQueued = false
		wakeFinalizer()
	}

	// Clear the allocation body.
	memzero(pointer, size)

	return pointer, sampled
}

// allocManual allocates pointer-free memory that remains live until freeManual.
func allocManual(size uintptr) unsafe.Pointer {
	if size == 0 {
		return alloc_zero(size, gclayout.NoPtrs.AsPtr())
	}
	ptr := alloc(size, gclayout.NoPtrs.AsPtr())

	gcLock.Lock()
	head := blockFromAddr(uintptr(ptr)).findHead()
	head.setState(blockStateMark)
	header := (*objHeader)(unsafe.Add(head.pointer(), bytesPerBlock-unsafe.Sizeof(objHeader{})))
	header.next = 1
	gcLock.Unlock()
	return ptr
}

func free(ptr unsafe.Pointer) {
	if ptr == nil {
		return
	}

	gcLock.Lock()
	addr := uintptr(ptr)
	if !isOnHeap(addr) || !isBlockStart(addr) {
		gcLock.Unlock()
		runtimeFatal("free: invalid pointer")
	}

	firstBlock := blockFromAddr(addr)
	state := firstBlock.state()
	if state != blockStateTail && state != blockStateHead && state != blockStateMark {
		gcLock.Unlock()
		runtimeFatal("free: invalid pointer")
	}

	// ptr must be the start of the object, so the block before it is no tail.
	if firstBlock != 0 && (firstBlock-1).state() == blockStateTail {
		gcLock.Unlock()
		runtimeFatal("free: invalid pointer")
	}

	lastBlock := firstBlock.findHead()
	header := (*objHeader)(unsafe.Add(lastBlock.pointer(), bytesPerBlock-unsafe.Sizeof(objHeader{})))
	if header.next != 1 {
		gcLock.Unlock()
		runtimeFatal("free: invalid pointer")
	}
	if memProfileSampled(lastBlock) {
		memProfileFree(lastBlock)
	}
	setBlockStates(firstBlock, lastBlock+1, 0)
	if !(lazySweep && sweepActive && lastBlock < sweepCursor) {
		insertFreeRange(regionOfBlock(firstBlock), firstBlock.pointer(), uintptr(lastBlock-firstBlock+1))
	}
	gcLock.Unlock()
}

//go:noinline
func freeTaskStack(addr uintptr) {
	ptr := unsafe.Pointer(addr)
	gcLock.Lock()
	firstBlock := blockFromAddr(addr)
	if gcAsserts && firstBlock.pointer() != ptr {
		runtimeFatal("gc: freeing pointer inside allocation")
	}
	lastBlock := firstBlock.findHead()
	if memProfileSampled(lastBlock) {
		memProfileFree(lastBlock)
	}
	setBlockStates(firstBlock, lastBlock+1, 0)
	if !(lazySweep && sweepActive && lastBlock < sweepCursor) {
		insertFreeRange(regionOfBlock(firstBlock), ptr, uintptr(lastBlock-firstBlock+1))
	}
	gcLock.Unlock()
}

// GC performs a garbage collection cycle.
func GC() {
	gcLock.Lock()
	runGC()
	finishSweep()
	gcLock.Unlock()

	// If the GC queued any finalizers, run them now that gcLock is free.
	if finalizersQueued {
		finalizersQueued = false
		wakeFinalizer()
	}
}

// runGC performs a garbage collection cycle. It is the internal implementation
// of the runtime.GC() function. The difference is that it returns the number of
// free bytes in the heap after the GC is finished.
//
//go:noheap
func runGC() (freeBytes uintptr) {
	if gcDebug {
		println("running collection cycle...")
	}

	var pauseStart int64
	if gcPauseStats {
		pauseStart = nanotime()
	}
	finishSweep()

	// Mark phase: mark all reachable objects, recursively.
	gcMarkReachable()

	if baremetal && hasScheduler {
		// Channel operations in interrupts may move task pointers around while we are marking.
		// Therefore we need to scan the runqueue separately.
		markedTaskQueue = task.Queue{}
	runqueueScan:
		runqueue := schedulerRunQueue()
		for !runqueue.Empty() {
			// Pop the next task off of the runqueue.
			t := runqueue.Pop()

			// Mark the task if it has not already been marked.
			markRoot(uintptr(unsafe.Pointer(runqueue)), uintptr(unsafe.Pointer(t)))

			// Push the task onto our temporary queue.
			markedTaskQueue.Push(t)
		}

		finishMark()

		// Restore the runqueue.
		i := interrupt.Disable()
		if !runqueue.Empty() {
			// Something new came in while finishing the mark.
			interrupt.Restore(i)
			goto runqueueScan
		}
		*runqueue = markedTaskQueue
		interrupt.Restore(i)
	} else {
		finishMark()
	}

	// Clear weak pointers to unreachable objects before scanFinalizers
	// resurrects finalizable objects.
	scanWeakHandles()

	// Detect finalizable objects that became unreachable and queue their
	// finalizers. This runs while the world is still stopped, after marking is
	// complete and before sweep frees anything.
	scanFinalizers()
	scanCleanups()

	// If we're using threads, resume all other threads before starting the
	// sweep.
	gcResumeWorld()

	// Sweep phase: free all non-marked objects and unmark marked objects for
	// the next collection cycle. This also rebuilds the free ranges list.
	if lazySweep {
		startSweep()
	} else {
		freeBytes = sweep()
	}
	if gcPauseStats {
		pauseRecord(&gcPauseHist, &gcPauseMax, nanotime()-pauseStart)
	}

	if memProfileEnabled {
		memProfileFlush()
	}

	if gcDebugVerbose {
		dumpHeap()
	}

	// The cycle is complete. Counted here rather than in GC() so that
	// collections triggered by an allocation are counted too. Every caller
	// holds gcLock, the same lock ReadMemStats reads it under.
	gcNumGC++

	if gcStats || gcDebug {
		free, largest := freeRangeStats(false)
		print("gc: n=", gcNumGC, " free=", uint(free), " largest=", uint(largest))
		if free != 0 {
			print(" frag=", fragmentation(free, largest))
		}
		println()
	}

	return
}

var (
	weakHandleList *weakHandle
	hasWeakHandles bool
)

func registerWeakHandle(h *weakHandle, ptr unsafe.Pointer) {
	gcLock.Lock()
	if isOnHeap(uintptr(ptr)) {
		hasWeakHandles = true
		h.next = weakHandleList
		weakHandleList = h
	}
	gcLock.Unlock()
}

func scanWeakHandles() {
	if !hasWeakHandles {
		return
	}
	prev := &weakHandleList
	for h := *prev; h != nil; {
		next := h.next
		addr := ^h.ptr
		if blockFromAddr(addr).findHead().state() != blockStateMark {
			h.ptr = 0
			*prev = next
			h.next = nil
		} else {
			prev = &h.next
		}
		h = next
	}
}

// markRoots reads all pointers from start to end (exclusive) and if they look
// like a heap pointer and are unmarked, marks them and scans that object as
// well (recursively). The starting address must be valid and aligned.
//
//go:noheap
func markRoots(start, end uintptr) {
	if gcDebug {
		println("mark from", start, "to", end, int(end-start))
	}
	if gcAsserts {
		if start >= end {
			runtimeFatal("gc: unexpected range to mark")
		}
		if start%unsafe.Alignof(start) != 0 {
			runtimeFatal("gc: unaligned start pointer")
		}
	}

	// Scan the range conservatively.
	scanConservative(start, end-start)
}

// scanConservative scans all possible pointer locations in a range and marks referenced heap allocations.
// The starting address must be valid and pointer-aligned.
//
//go:noheap
func scanConservative(addr, len uintptr) {
	for len >= unsafe.Sizeof(addr) {
		root := *(*uintptr)(unsafe.Pointer(addr))
		markRoot(addr, root)
		if gcScanSwapped {
			markRoot(addr, root<<8|root>>8)
		}

		addr += unsafe.Alignof(addr)
		len -= unsafe.Alignof(addr)
	}
}

// markCurrentGoroutineStack keeps the current stack and its task alive. With
// the precise GC, markLiveStack scans the live part.
func markCurrentGoroutineStack(sp uintptr) {
	markRoot(0, sp)
}

// stackBodySize rounds size up to the size that alloc really provides. The last
// word of such an object sits right before its header.
func stackBodySize(size uintptr) uintptr {
	header := unsafe.Sizeof(objHeader{})
	return (size+header+bytesPerBlock-1)&^(bytesPerBlock-1) - header
}

// markLiveStack scans the live part of the current goroutine stack now, before
// later calls on this stack overwrite the registers pushed by scanCurrentStack.
func markLiveStack(sp uintptr) {
	if isOnHeap(sp) {
		last := blockFromAddr(sp).findHead()
		end := last.address() + bytesPerBlock - unsafe.Sizeof(objHeader{})
		start := sp - task.StackSpillBelowSP
		if base := last.findStart().address(); start < base {
			start = base
		}
		if end > start {
			scanConservative(start, end-start)
		}
	}
}

// finishMark finishes the marking process by scanning all heap objects on scanList.
//
//go:noheap
func finishMark() {
	for {
		// Remove an object from the scan list.
		obj := scanList
		if obj == nil {
			return
		}
		scanList = (*objHeader)(unsafe.Pointer(obj.next))

		// Check if the object may contain pointers.
		if obj.layout.pointerFree() {
			// This object doesn't contain any pointers.
			// This is a fast path for objects like make([]int, 4096).
			// It skips the length calculation.
			if obj.layout.isStack() {
				// A goroutine stack, of which only parts are roots.
				header := uintptr(unsafe.Pointer(obj))
				stackReached(blockFromAddr(header).findStart().address(), header)
			}
			continue
		}

		// Find the last block in the object.
		// This block contains the header.
		lastBlock := blockFromAddr(uintptr(unsafe.Pointer(obj)))

		// Find the first block in the allocation.
		firstBlock := lastBlock.findStart()

		// Compute the size of the allocation.
		bodySize := uintptr(lastBlock-firstBlock)*bytesPerBlock + (bytesPerBlock - unsafe.Sizeof(objHeader{}))

		// Scan the object.
		obj.layout.scan(firstBlock.address(), bodySize)
	}
}

// mark a GC root at the address addr.
//
//go:noheap
func markRoot(addr, root uintptr) {
	// Find the heap block corresponding to the root.
	if !isOnHeap(root) {
		// This is not a heap pointer.
		return
	}
	block := blockFromAddr(root)

	// Find the head of the corresponding object.
	if block.state() == blockStateFree {
		// The to-be-marked object doesn't actually exist.
		// This could either be a dangling pointer (oops!) but most likely
		// just a false positive.
		return
	}
	head := block.findHead()

	// Mark the object.
	if head.state() == blockStateMark {
		// This object is already marked.
		return
	}
	if gcDebug {
		println("found unmarked pointer", root, "at address", addr)
	}
	head.setState(blockStateMark)

	// Add the object to the scan list.
	header := (*objHeader)(unsafe.Add(head.pointer(), bytesPerBlock-unsafe.Sizeof(objHeader{})))
	header.next = uintptr(unsafe.Pointer(scanList))
	scanList = header
}

// Sweep goes through all memory and frees unmarked memory.
//
//go:noheap
func sweep() uintptr {
	var freeBlocks uintptr
	for i := numHeapRegions - 1; i >= 0; i-- {
		freeBlocks += sweepHeapRegion(i)
	}

	if gcDebugVerbose {
		println("free ranges after sweep:")
		freeRangeStats(true)
	}

	return freeBlocks * bytesPerBlock
}

// sweepHeapRegion sweeps one heap region and rebuilds its free ranges list.
// It returns the number of free blocks.
//
//go:noheap
func sweepHeapRegion(region int) uintptr {
	// Discard the old free ranges list.
	freeRanges[region] = nil

	// Scan backwards through the block metadata. Objects and free ranges never
	// cross the start of a region.
	base := regionBase(region)
	block := regionTop(region)
	var freeBlocks uintptr
	for {
		// Scan backwards until we find a marked head.
		// Free the blocks as we go, a whole state word or byte at a time if it
		// holds no marked block.
		freeEnd := block
		for block > base {
			if freed := freeStatesBelow(block, base); freed != 0 {
				block -= freed
				continue
			}
			if (block - 1).state() == blockStateMark {
				break
			}
			block--
			if memProfileSampled(block) && block.state() == blockStateHead {
				memProfileFree(block)
			}
			block.free()
		}

		if freeLen := uintptr(freeEnd - block); freeLen > 0 {
			// Insert the freed blocks.
			freeBlocks += freeLen
			insertFreeRange(region, block.pointer(), freeLen)
		}

		if block == base {
			// There are no more blocks to sweep.
			break
		}

		// Unmark the next head.
		block--
		header := (*objHeader)(unsafe.Add(block.pointer(), bytesPerBlock-unsafe.Sizeof(objHeader{})))
		if header.next != 1 {
			block.unmark()
		}

		// Skip the tail.
		block = block.findStart()
	}
	return freeBlocks
}

// Incremental sweep state, used when lazySweep is set. Blocks below sweepCursor
// have not been swept yet, and allocation never uses them.
var (
	sweepActive    bool
	sweepCursor    gcBlock
	sweepRegion    int     // the heap region that holds sweepCursor
	sweepFreeEnd   gcBlock // end of the pending free run that ends at sweepCursor
	sweepFreed     uintptr // blocks freed by the current sweep
	sweepGrowCheck bool    // apply the headroom check when the sweep ends
)

// EXPERIMENT: pause histograms, log2 buckets of nanoseconds.
var (
	gcPauseHist    [40]uint32
	gcPauseMax     int64
	sweepSomeHist  [40]uint32
	sweepSomeMax   int64
	sweepSomeCalls uint32
)

func pauseRecord(hist *[40]uint32, max *int64, ns int64) {
	b := 0
	for v := ns; v > 1 && b < 39; v >>= 1 {
		b++
	}
	hist[b]++
	if ns > *max {
		*max = ns
	}
}

func pausePercentile(hist *[40]uint32, p uint32) int64 {
	var total uint32
	for _, c := range hist {
		total += c
	}
	if total == 0 {
		return 0
	}
	want := (total*p + 99) / 100
	var seen uint32
	for b, c := range hist {
		seen += c
		if seen >= want {
			return int64(1) << b
		}
	}
	return 0
}

//go:linkname gcPauseReport
func gcPauseReport() {
	var n uint32
	for _, c := range gcPauseHist {
		n += c
	}
	println("collections:", n, " pause p50 <", pausePercentile(&gcPauseHist, 50), "ns  p99 <", pausePercentile(&gcPauseHist, 99), "ns  max", gcPauseMax, "ns")
	println("sweepSome calls:", sweepSomeCalls, " p50 <", pausePercentile(&sweepSomeHist, 50), "ns  p99 <", pausePercentile(&sweepSomeHist, 99), "ns  max", sweepSomeMax, "ns")
}

// sweepChunk is the least sweep work done after a failed pop, counted as in
// sweepSome. Larger requests do sweepScale times their size, so they need fewer
// steps.
const (
	sweepChunk     = 1024
	sweepHeapShift = 4 // baremetal does at most 1/16 of the heap's blocks in work per step
	sweepScale     = 4
)

// sweepStep returns the sweep work to do after a failed pop. A small baremetal
// heap cannot grow, so there a step is a fixed fraction of the heap.
func sweepStep(neededBlocks uintptr) uintptr {
	n := uintptr(sweepChunk)
	if baremetal {
		n = min(n, max(uintptr(endBlock)>>sweepHeapShift, 1))
	}
	return max(n, sweepScale*neededBlocks)
}

// startSweep starts an incremental sweep after a mark phase.
func startSweep() {
	freeRanges = [numHeapRegions]*freeRange{}
	sweepActive = true
	sweepRegion = primaryHeapRegion
	sweepCursor = endBlock
	sweepFreeEnd = endBlock
	sweepFreed = 0
}

// allocPendingRun takes n blocks from the top of the pending free run, which
// is swept but not on the free list, in heap region sweepRegion. The sweep
// keeps extending the run down from the cursor, so nothing has to be merged
// later. It returns nil if the run is too short.
func allocPendingRun(n uintptr) unsafe.Pointer {
	if uintptr(sweepFreeEnd-sweepCursor) < n {
		return nil
	}
	sweepFreeEnd -= gcBlock(n)
	sweepFreed += n
	return sweepFreeEnd.pointer()
}

// sweepSome does about n units of sweep work, the same way sweep does. Each
// state word or byte freed whole, each block handled alone and each step over
// a live object's tails costs one unit. The tails of the last object are always
// skipped in full, so a step can go over n by one object. A free run that
// reaches the cursor is kept pending until a live object ends it, so free
// ranges are not split. Allocation can take blocks from the pending run in
// the meantime, see allocPendingRun.
func sweepSome(n uintptr) {
	block := sweepCursor
	freeEnd := sweepFreeEnd
	base := regionBase(sweepRegion)
	for {
		for block > base {
			if n != 0 {
				if freed := freeStatesBelow(block, base); freed != 0 {
					n--
					block -= freed
					continue
				}
			}
			if (block - 1).state() == blockStateMark {
				break
			}
			if n == 0 {
				sweepCursor = block
				sweepFreeEnd = freeEnd
				return
			}
			n--
			block--
			if memProfileSampled(block) && block.state() == blockStateHead {
				memProfileFree(block)
			}
			block.free()
		}
		if freeLen := uintptr(freeEnd - block); freeLen > 0 {
			sweepFreed += freeLen
			insertFreeRange(sweepRegion, block.pointer(), freeLen)
		}
		if block == base {
			if numHeapRegions == 1 || sweepRegion == 0 {
				break
			}
			// Continue at the top of the region below.
			sweepRegion--
			base = regionBase(sweepRegion)
			block = regionTop(sweepRegion)
			freeEnd = block
			continue
		}
		block--
		header := (*objHeader)(unsafe.Add(block.pointer(), bytesPerBlock-unsafe.Sizeof(objHeader{})))
		if header.next != 1 {
			block.unmark()
		}
		var steps uintptr
		block, steps = block.findStartSteps()
		n -= min(n, steps)
		freeEnd = block
		if n == 0 {
			sweepCursor = block
			sweepFreeEnd = freeEnd
			return
		}
		n--
	}
	sweepActive = false
	sweepCursor = 0
	sweepFreeEnd = 0
	if sweepGrowCheck {
		sweepGrowCheck = false
		heapSize := heapUsableSize()
		if sweepFreed*bytesPerBlock < heapSize/2 {
			growHeap()
		}
	}
}

// finishSweep sweeps the rest of the heap.
func finishSweep() {
	if lazySweep && sweepActive {
		sweepSome(^uintptr(0))
	}
}

// freeRangeStats returns the total number of free blocks and the length of the
// longest free range. If dump is set it also prints each range length with its
// count, and the fragmentation.
func freeRangeStats(dump bool) (free, largest uintptr) {
	for i := range freeRanges {
		if dump && numHeapRegions > 1 {
			println("region", i)
		}
		for rangeWithLength := freeRanges[i]; rangeWithLength != nil; rangeWithLength = rangeWithLength.nextLen {
			count := uintptr(1)
			for nextWithLen := rangeWithLength.nextWithLen; nextWithLen != nil; nextWithLen = nextWithLen.next {
				count++
			}
			if dump {
				println("-", uint(rangeWithLength.len), "x", uint(count))
			}
			free += rangeWithLength.len * count
			largest = max(largest, rangeWithLength.len)
		}
	}
	if dump && free != 0 {
		println("fragmentation:", fragmentation(free, largest), "%")
	}
	return
}

// fragmentation returns the percentage of free blocks outside the longest
// free range.
func fragmentation(free, largest uintptr) uint {
	return uint(100 - largest*100/free)
}

// dumpHeap can be used for debugging purposes. It dumps the state of each heap
// block to standard output.
func dumpHeap() {
	println("heap:")
	for block := gcBlock(0); block < endBlock; block++ {
		switch block.state() {
		case blockStateHead:
			print("*")
		case blockStateTail:
			print("-")
		case blockStateMark:
			print("#")
		default: // free
			print("·")
		}
		if block%64 == 63 || block+1 == endBlock {
			println()
		}
	}
}

// ReadMemStats populates m with memory statistics.
//
// The returned memory statistics are up to date as of the
// call to ReadMemStats. This would not do GC implicitly for you.
func ReadMemStats(m *MemStats) {
	gcLock.Lock()
	finishSweep()

	// Calculate the raw size of the heap.
	m.Sys = uint64(heapSysSize())
	m.HeapSys = uint64(heapUsableSize())
	heapEnd := heapEnd
	metadataStart := metadataStart
	// TODO: should GCSys include objHeaders?
	m.GCSys = uint64(heapEnd - uintptr(metadataStart))
	m.HeapReleased = 0 // always 0, we don't currently release memory back to the OS.

	// Count live heads and tails.
	var liveHeads, liveTails uintptr
	endBlock := endBlock
	metadataEnd := unsafe.Add(metadataStart, (endBlock+(blocksPerStateByte-1))/blocksPerStateByte)
	for meta := metadataStart; meta != metadataEnd; meta = unsafe.Add(meta, 1) {
		// Since we are outside of a GC, nothing is marked.
		// A bit in the low nibble implies a head.
		// A bit in the high nibble implies a tail.
		stateByte := *(*byte)(unsafe.Pointer(meta))
		liveHeads += uintptr(count4LUT[stateByte&blockStateEach])
		liveTails += uintptr(count4LUT[stateByte>>blocksPerStateByte])
	}

	// Add heads and tails to count live blocks.
	liveBlocks := liveHeads + liveTails
	liveBytes := uint64(liveBlocks * bytesPerBlock)
	m.HeapInuse = liveBytes
	m.HeapAlloc = liveBytes
	m.HeapObjects = uint64(liveHeads)
	m.Alloc = liveBytes

	// Subtract live blocks from total blocks to count free blocks.
	freeBlocks := uintptr(heapBlockCount()) - liveBlocks
	m.HeapIdle = uint64(freeBlocks * bytesPerBlock)

	// Record the number of allocated objects.
	gcMallocs := gcMallocs
	m.Mallocs = gcMallocs

	// Subtract live objects from allocated objects to count freed objects.
	m.Frees = gcMallocs - uint64(liveHeads)

	// Record the total allocated bytes.
	m.TotalAlloc = gcTotalAlloc

	// Record the number of completed collection cycles.
	m.NumGC = gcNumGC

	gcLock.Unlock()
}

func mallocs() uint64 {
	gcLock.Lock()
	mallocs := gcMallocs
	gcLock.Unlock()
	return mallocs
}

// count4LUT is a lookup table used to count set bits in a 4-bit mask.
// TODO: replace with popcnt when available
var count4LUT = [16]uint8{
	0b0000: 0,
	0b0001: 1,
	0b0010: 1,
	0b0011: 2,
	0b0100: 1,
	0b0101: 2,
	0b0110: 2,
	0b0111: 3,
	0b1000: 1,
	0b1001: 2,
	0b1010: 2,
	0b1011: 3,
	0b1100: 2,
	0b1101: 3,
	0b1110: 3,
	0b1111: 4,
}

func SetFinalizer(obj any, finalizer any) {
	// Validate the arguments up front, like the standard library does, so misuse
	// fails fast at registration instead of corrupting state when the finalizer
	// is later invoked. abi.KindOf cannot inspect a func's signature, so the
	// exact func(*T) match is not checked; the closure ABI is uniform for any
	// single pointer argument, which is why callFinalizer can reinterpret it.
	if abi.KindOf(obj) != abi.Pointer {
		runtimeFatal("runtime.SetFinalizer: first argument is not a pointer")
	}
	if finalizer != nil && abi.KindOf(finalizer) != abi.Func {
		runtimeFatal("runtime.SetFinalizer: second argument is not a function")
	}

	// For an interface holding a pointer, the value word is the pointer itself.
	objPtr := (*_interface)(unsafe.Pointer(&obj)).value
	if objPtr == nil {
		// A nil pointer has nothing to finalize.
		return
	}

	gcLock.Lock()
	addr := uintptr(objPtr)
	manual := false
	if isOnHeap(addr) {
		head := blockFromAddr(addr).findHead()
		header := (*objHeader)(unsafe.Add(head.pointer(), bytesPerBlock-unsafe.Sizeof(objHeader{})))
		manual = header.next == 1
	}
	gcLock.Unlock()
	if manual && finalizer != nil {
		runtimeFatal("runtime.SetFinalizer: manual allocation")
	}

	registerFinalizer(uintptr(objPtr), finalizer)
}

// poolGCCount is the number of collections so far, for sync.Pool.
func poolGCCount() uint32 { return gcNumGC }
