//go:build gc.conservative || gc.precise

package runtime

// The -gc=conservative and -gc=precise memory managers are mark/sweep
// collectors over a single flat range of memory, heapStart..heapEnd.
//
// calculateHeapAddresses splits this range into 3 regions:
//   - The blocks, at heapStart..endsBitmap. Every allocation is a run of blocks
//     of 4 pointers each (see bytesPerBlock), so every object is aligned.
//   - The ends bitmap, one bit per block.
//   - The visited bitmap, one bit per block.
//
// Every block belongs to exactly one object or one free range. The last block
// of an object is its "end" and holds an objHeader in its last bytes. Outside a
// collection, the ends bitmap holds the end of every allocated object and
// nothing else. In particular, the ends of free ranges are never in it.
//
// The allocator takes the shortest free range that is long enough (see
// freeRanges) and puts any leftover blocks back on the list. It then sets the
// end bit of the new object and initializes the header.
//
// If no range is long enough, a collection runs. It first clears the visited
// bitmap and adds the ends of all free ranges to both bitmaps, so the ends
// bitmap now has an end for every block run. Marking a pointer then works as
// follows:
//  1. Find the block holding the address. Addresses outside the blocks are
//     ignored.
//  2. Set visited bits from that block up to the next end. Stop early if one of
//     them was already visited: the pointer is then into a marked object or a
//     free range, whose ends were visited up front.
//  3. Otherwise put the header of the end block on scanList.
//
// Each bitmap word is crossed at most once per collection, so marking is linear
// in the heap size even with many pointers into one large object. finishMark
// scans every object on scanList, finding its first block by searching the ends
// bitmap backwards.
//
// The sweep then removes the free range ends from the ends bitmap and splits
// the object ends into the live (visited) ends, which stay in the ends bitmap,
// and the dead ends, which replace the visited bitmap together with the free
// range ends. Manual allocations stay live
// until free even when they were not visited. buildFreeRanges then rebuilds the
// free list: every run of blocks between a live end and the dead or free end
// above it is free.
//
// If there is still not enough free space, the heap is grown when possible (see
// setHeapEnd), and otherwise the allocation fails with "out of memory".

import (
	"internal/gclayout"
	"internal/reflectlite"
	"internal/task"
	"math/bits"
	"runtime/interrupt"
	"unsafe"
)

const gcDebug = false        // verbose tracing, includes gcStats
const gcStats = false        // one summary line per GC, heap growth and out of memory
const gcDebugVerbose = false // dump heap state after every collection
const needsStaticHeap = true

// Some globals + constants for the entire GC.

const (
	wordsPerBlock = 4 // number of pointers in an allocated block
	bytesPerBlock = wordsPerBlock * unsafe.Sizeof(heapStart)
	maskSizeBytes = unsafe.Sizeof(gcMask(0)) // size of a bitmap word in bytes
	maskSizeBits  = 8 * maskSizeBytes        // size of a bitmap word in bits
)

var (
	endsBitmap    uintptr     // start of the ends bitmap, just past the last block
	visitedBitmap uintptr     // start of the visited bitmap
	bitmapSize    uintptr     // size of each bitmap in bytes
	scanList      *objHeader  // scanList is a singly linked list of heap objects that have been marked but not scanned
	freeRanges    *freeRange  // freeRanges is a linked list of free block ranges
	endBlock      gcBlock     // the block just past the end of the available space
	gcManual      uintptr     // number of live manual allocations
	gcTotalAlloc  uint64      // total number of bytes allocated
	gcMallocs     uint64      // total number of allocations
	gcNumGC       uint32      // total number of completed collection cycles
	gcLock        task.PMutex // lock to avoid race conditions on multicore systems
)

// markedTaskQueue holds the tasks that runGC has already marked while scanning
// the runqueue. It is a package level variable because a local would have its
// address taken by Queue.Push, which makes it escape and allocate at -opt=0.
// The collector must never allocate. Every runGC caller holds gcLock, so a
// single shared queue is safe.
var markedTaskQueue task.Queue

// The block number in the pool.
type gcBlock uintptr

// blockFromAddr returns a block given an address somewhere in the heap (which
// might not be heap-aligned).
func blockFromAddr(addr uintptr) gcBlock {
	if gcAsserts && (addr < heapStart || addr >= endsBitmap) {
		runtimeFatal("gc: trying to get block from invalid address")
	}
	return gcBlock((addr - heapStart) / bytesPerBlock)
}

// Return a pointer to the start of the allocated object.
func (b gcBlock) pointer() unsafe.Pointer {
	return unsafe.Pointer(b.address())
}

// Return the address of the start of the allocated object.
func (b gcBlock) address() uintptr {
	addr := heapStart + uintptr(b)*bytesPerBlock
	if gcAsserts && addr > endsBitmap {
		runtimeFatal("gc: block pointing inside metadata")
	}
	return addr
}

// header returns the object header, which sits at the end of an end block.
func (b gcBlock) header() *objHeader {
	return (*objHeader)(unsafe.Pointer(b.address() + bytesPerBlock - unsafe.Sizeof(objHeader{})))
}

// bitmapWord returns the word of the bitmap at base that holds the bit for b.
func bitmapWord(base uintptr, b gcBlock) *gcMask {
	return (*gcMask)(unsafe.Pointer(base + maskSizeBytes*(uintptr(b)/maskSizeBits)))
}

// blockBit returns the bit for b within its bitmap word.
func blockBit(b gcBlock) gcMask {
	return 1 << (uintptr(b) % maskSizeBits)
}

// isVisited returns whether b is set in the visited bitmap.
func (b gcBlock) isVisited() bool {
	return *bitmapWord(visitedBitmap, b)&blockBit(b) != 0
}

// findEnd returns the end block of the object or free range containing b.
// Outside a collection free ranges have no end, so b must be allocated.
// It returns endBlock if there is no end at or after b.
func (b gcBlock) findEnd() gcBlock {
	word := bitmapWord(endsBitmap, b)
	mask := *word &^ (blockBit(b) - 1)
	for mask == 0 {
		b = (b | gcBlock(maskSizeBits-1)) + 1
		if b >= endBlock {
			return endBlock
		}
		word = (*gcMask)(unsafe.Add(unsafe.Pointer(word), maskSizeBytes))
		mask = *word
	}
	return b&^gcBlock(maskSizeBits-1) + gcBlock(lowestBit(mask))
}

// lowestBit returns the index of the lowest set bit in a nonzero mask.
func lowestBit(mask gcMask) uintptr {
	if hasFastCLZ {
		return uintptr(bits.TrailingZeros64(uint64(mask)))
	}
	var i uintptr
	for mask&1 == 0 {
		mask >>= 1
		i++
	}
	return i
}

// highestBit returns the index of the highest set bit in a nonzero mask.
func highestBit(mask gcMask) uintptr {
	if hasFastCLZ {
		return 63 - uintptr(bits.LeadingZeros64(uint64(mask)))
	}
	var i uintptr
	for mask > 1 {
		mask >>= 1
		i++
	}
	return i
}

// bitmapScanBackwards returns the highest index below idx that is set in the
// bitmap at base. It returns ^uintptr(0) if there is none.
func bitmapScanBackwards(base uintptr, idx uintptr) uintptr {
	idx--
	if idx == ^uintptr(0) {
		return idx
	}

	// Shift the bits above idx out of its word, so idx is the top bit.
	maskAddr := base + maskSizeBytes*(idx/maskSizeBits)
	mask := *(*gcMask)(unsafe.Pointer(maskAddr)) << ((maskSizeBits - 1) - idx%maskSizeBits)
	if mask == 0 {
		// Skip back to the next nonzero word, with idx at its top bit.
		idx |= maskSizeBits - 1
		for {
			idx -= maskSizeBits
			if idx == ^uintptr(0) {
				return idx
			}
			maskAddr -= maskSizeBytes
			mask = *(*gcMask)(unsafe.Pointer(maskAddr))
			if mask != 0 {
				break
			}
		}
	}
	return idx - (maskSizeBits - 1 - highestBit(mask))
}

// objHeader is a structure appended to every heap object to hold metadata.
type objHeader struct {
	// next links the GC scan list. Manual allocations set the low bit, which a
	// header address never has, and store their length in blocks above it.
	next uintptr

	// layout holds the layout bitmap used to find pointers in the object.
	layout gcLayout
}

// isManual returns whether the header belongs to a manual allocation.
func (h *objHeader) isManual() bool {
	return h.next&1 != 0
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

// insertFreeRange inserts a range of len blocks starting at ptr into the free list.
func insertFreeRange(ptr unsafe.Pointer, len uintptr) {
	if gcAsserts && len == 0 {
		runtimeFatal("gc: insert 0-length free range")
	}

	// Find the insertion point by length.
	// Skip until the next range is at least the target length.
	insDst := &freeRanges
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

// popFreeRange removes a range of len blocks from the freeRanges list.
// It returns nil if there are no sufficiently long ranges.
func popFreeRange(len uintptr) unsafe.Pointer {
	if gcAsserts && len == 0 {
		runtimeFatal("gc: pop 0-length free range")
	}

	// Find the removal point by length.
	// Skip until the next range is at least the target length.
	remDst := &freeRanges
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
			insertFreeRange(leftover, leftoverLen)
		}
	}
	return ptr
}

// toggleFree flips the bit of every free range end in the bitmap at base.
func toggleFree(base uintptr) {
	for r := freeRanges; r != nil; r = r.nextLen {
		last := gcBlock(r.len - 1)
		b := blockFromAddr(uintptr(unsafe.Pointer(r))) + last
		*bitmapWord(base, b) ^= blockBit(b)
		for m := r.nextWithLen; m != nil; m = m.next {
			b := blockFromAddr(uintptr(unsafe.Pointer(m))) + last
			*bitmapWord(base, b) ^= blockBit(b)
		}
	}
}

// inFreeRange returns whether addr is inside a free range. It walks the whole
// free list, so it is only meant for assertions.
func inFreeRange(addr uintptr) bool {
	for r := freeRanges; r != nil; r = r.nextLen {
		size := r.len * bytesPerBlock
		if addr-uintptr(unsafe.Pointer(r)) < size {
			return true
		}
		for m := r.nextWithLen; m != nil; m = m.next {
			if addr-uintptr(unsafe.Pointer(m)) < size {
				return true
			}
		}
	}
	return false
}

func isOnHeap(ptr uintptr) bool {
	return ptr >= heapStart && ptr < endsBitmap
}

// Initialize the memory allocator.
// No memory may be allocated before this is called. That means the runtime and
// any packages the runtime depends upon may not allocate memory during package
// initialization.
func initHeap() {
	calculateHeapAddresses()

	// Clear the ends bitmap: there are no objects yet.
	memzero(unsafe.Pointer(endsBitmap), bitmapSize)

	// Create the initial free range.
	if endBlock > 0 {
		r := (*freeRange)(unsafe.Pointer(heapStart))
		*r = freeRange{len: uintptr(endBlock)}
		freeRanges = r
	}
}

// setHeapEnd is called to expand the heap. The heap can only grow, not shrink.
// Also, the heap should grow substantially each time otherwise growing the heap
// will be expensive.
func setHeapEnd(newHeapEnd uintptr) {
	if gcAsserts && newHeapEnd <= heapEnd {
		runtimeFatal("gc: setHeapEnd didn't grow the heap")
	}

	// Move the ends bitmap to its new location and clear the new part.
	oldEndsBitmap := endsBitmap
	oldBitmapSize := bitmapSize
	oldEndBlock := endBlock
	heapEnd = newHeapEnd
	calculateHeapAddresses()
	memmove(unsafe.Pointer(endsBitmap), unsafe.Pointer(oldEndsBitmap), oldBitmapSize)
	memzero(unsafe.Pointer(endsBitmap+oldBitmapSize), bitmapSize-oldBitmapSize)
	if endBlock == oldEndBlock {
		// The heap grew by less than a block.
		return
	}

	// Put the ends of all free ranges, including the new one, in the visited
	// bitmap. Rebuilding the list merges the new range with free space below it.
	memzero(unsafe.Pointer(visitedBitmap), bitmapSize)
	last := endBlock - 1
	*bitmapWord(visitedBitmap, last) = blockBit(last)
	toggleFree(visitedBitmap)
	buildFreeRanges()
}

// calculateHeapAddresses initializes the heap layout variables based on
// heapStart and heapEnd.
//
// This function can be called again when the heap size increases. The caller is
// responsible for moving the ends bitmap to the new location.
func calculateHeapAddresses() {
	totalSize := heapEnd - heapStart

	// Every bitmap word covers maskSizeBits blocks and needs a word in both
	// bitmaps. Size the bitmaps to exactly cover the blocks, so that no bit
	// past the last block is ever set.
	const groupSize = maskSizeBits*bytesPerBlock + 2*maskSizeBytes
	words := totalSize / groupSize
	numBlocks := words * maskSizeBits
	if rest := totalSize % groupSize; rest >= bytesPerBlock+2*maskSizeBytes {
		numBlocks += (rest - 2*maskSizeBytes) / bytesPerBlock
		words++
	}
	endBlock = gcBlock(numBlocks)
	bitmapSize = words * maskSizeBytes
	endsBitmap = heapStart + numBlocks*bytesPerBlock
	visitedBitmap = endsBitmap + bitmapSize

	if gcDebug {
		println("heapStart:     ", heapStart)
		println("heapEnd:       ", heapEnd)
		println("total size:    ", totalSize)
		println("bitmap size:   ", bitmapSize)
		println("endsBitmap:    ", endsBitmap)
		println("visitedBitmap: ", visitedBitmap)
		println("# of blocks:   ", numBlocks)
	}
	if gcAsserts && (bitmapSize*8 < numBlocks || visitedBitmap+bitmapSize > heapEnd) {
		// sanity check
		runtimeFatal("gc: metadata array is too small")
	}
}

// alloc tries to find some free space on the heap, possibly doing a garbage
// collection cycle if needed. If no space is free, it panics.
//
//go:noinline
func alloc(size uintptr, layout unsafe.Pointer) unsafe.Pointer {
	if size == 0 {
		return alloc_zero(size, layout)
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

	// Acquire a range of free blocks.
	var ranGC bool
	var grewHeap bool
	var pointer unsafe.Pointer
	for {
		pointer = popFreeRange(neededBlocks)
		if pointer != nil {
			break
		}

		if !ranGC {
			// Run the collector and try again.
			freeBytes := runGC()
			ranGC = true
			heapSize := endsBitmap - heapStart
			if freeBytes < heapSize/2 {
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
		if growHeap() {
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
		runtimeFatal("out of memory")
	}

	// Mark the end of the object.
	last := blockFromAddr(uintptr(pointer)) + gcBlock(neededBlocks) - 1
	*bitmapWord(endsBitmap, last) |= blockBit(last)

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

	// Return a pointer to this allocation.
	return pointer
}

// allocManual allocates pointer-free memory that remains live until freeManual.
func allocManual(size uintptr) unsafe.Pointer {
	if size == 0 {
		return alloc_zero(size, gclayout.NoPtrs.AsPtr())
	}
	ptr := alloc(size, gclayout.NoPtrs.AsPtr())

	gcLock.Lock()
	first := blockFromAddr(uintptr(ptr))
	last := first.findEnd()
	last.header().next = uintptr(last-first+1)<<1 | 1
	gcManual++
	gcLock.Unlock()
	return ptr
}

func free(ptr unsafe.Pointer) {
	if ptr == nil {
		return
	}

	gcLock.Lock()
	addr := uintptr(ptr)
	if !isOnHeap(addr) || (addr-heapStart)%bytesPerBlock != 0 {
		gcLock.Unlock()
		runtimeFatal("free: invalid pointer")
	}

	// The header of a manual allocation records its length, which rejects
	// pointers into the middle of it.
	first := blockFromAddr(addr)
	last := first.findEnd()
	if last == endBlock {
		gcLock.Unlock()
		runtimeFatal("free: invalid pointer")
	}
	header := last.header()
	length := uintptr(last - first + 1)
	if header.next != length<<1|1 {
		gcLock.Unlock()
		runtimeFatal("free: invalid pointer")
	}
	*bitmapWord(endsBitmap, last) &^= blockBit(last)
	gcManual--
	insertFreeRange(ptr, length)
	gcLock.Unlock()
}

//go:noinline
func freeTaskStack(addr uintptr) {
	ptr := unsafe.Pointer(addr)
	gcLock.Lock()
	first := blockFromAddr(addr)
	if gcAsserts && first.pointer() != ptr {
		runtimeFatal("gc: freeing pointer inside allocation")
	}
	last := first.findEnd()
	*bitmapWord(endsBitmap, last) &^= blockBit(last)
	insertFreeRange(ptr, uintptr(last-first+1))
	gcLock.Unlock()
}

// GC performs a garbage collection cycle.
func GC() {
	gcLock.Lock()
	runGC()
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

	// Add the free range ends to both bitmaps, so that marking stops at them.
	memzero(unsafe.Pointer(visitedBitmap), bitmapSize)
	toggleFree(endsBitmap)
	toggleFree(visitedBitmap)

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

	// Detect finalizable objects that became unreachable and queue their
	// finalizers. This runs while the world is still stopped, after marking is
	// complete and before sweep frees anything.
	scanFinalizers()

	// If we're using threads, resume all other threads before starting the
	// sweep.
	gcResumeWorld()

	// Sweep phase: free all unvisited objects and rebuild the free ranges list.
	freeBytes = sweep()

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

// markRoots reads all pointers from start to end (exclusive) and if they look
// like a heap pointer and are unmarked, marks them and scans that object as
// well (recursively). The starting address must be valid and aligned.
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

func markCurrentGoroutineStack(sp uintptr) {
	// This could be optimized by only marking the stack area that's currently
	// in use.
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
		last := blockFromAddr(sp).findEnd()
		if last == endBlock {
			return
		}
		end := uintptr(unsafe.Pointer(last.header()))
		if end > sp {
			scanConservative(sp, end-sp)
		}
	}
}

// finishMark finishes the marking process by scanning all heap objects on scanList.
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
				stackReached(uintptr(unsafe.Pointer(obj)))
			}
			continue
		}

		// The object starts after the previous end, which belongs to the
		// previous object or free range.
		end := uintptr(unsafe.Pointer(obj))
		lastBlock := uintptr(blockFromAddr(end))
		firstBlock := gcBlock(bitmapScanBackwards(endsBitmap, lastBlock) + 1)
		start := firstBlock.address()

		// Scan the object.
		obj.layout.scan(start, end-start)
	}
}

// mark a GC root at the address addr.
func markRoot(addr, root uintptr) {
	// Find the heap block corresponding to the root.
	if !isOnHeap(root) {
		// This is not a heap pointer.
		return
	}
	block := uintptr(blockFromAddr(root))

	// Visit blocks up to the next end, a bitmap word at a time.
	ends := endsBitmap
	visited := visitedBitmap
	for {
		wordOffset := maskSizeBytes * (block / maskSizeBits)
		bit := gcMask(1) << (block % maskSizeBits)

		// Subtracting bit clears the next end at or above it and sets all bits
		// in between. The xor gives the blocks from bit up to that end.
		endMask := *(*gcMask)(unsafe.Pointer(ends + wordOffset))
		newVisit := (endMask - bit) ^ endMask

		visitedPtr := (*gcMask)(unsafe.Pointer(visited + wordOffset))
		oldVisit := *visitedPtr
		*visitedPtr = oldVisit | newVisit
		if oldVisit&newVisit != 0 {
			// This object or free range was already visited.
			return
		}

		if newVisit&endMask != 0 {
			// Found the end, which is the highest visited bit.
			block = block&^(maskSizeBits-1) + highestBit(newVisit)
			break
		}

		// Continue with the next bitmap word.
		block = (block | (maskSizeBits - 1)) + 1
		if gcAsserts && block >= uintptr(endBlock) {
			runtimeFatal("gc: heap block without an end")
		}
	}

	header := gcBlock(block).header()
	if header.isManual() {
		// Manual allocations are pointer-free and live until free.
		return
	}
	if gcDebug {
		println("found unmarked pointer", root, "at address", addr)
	}

	// Add the object to the scan list.
	header.next = uintptr(unsafe.Pointer(scanList))
	scanList = header
}

// isMarked returns whether the object containing addr was visited by the
// current collection. It must only be called between marking and sweep.
func isMarked(addr uintptr) bool {
	end := blockFromAddr(addr).findEnd()
	return end != endBlock && end.isVisited()
}

// sweep frees all unvisited objects and rebuilds the free list.
func sweep() uintptr {
	// Remove the free range ends from the ends bitmap, leaving object ends only.
	toggleFree(endsBitmap)

	// Keep the visited ends in the ends bitmap, and move the dead ends to the
	// visited bitmap.
	ends := endsBitmap
	visited := visitedBitmap
	for offset := uintptr(0); offset < bitmapSize; offset += maskSizeBytes {
		endsPtr := (*gcMask)(unsafe.Pointer(ends + offset))
		visitedPtr := (*gcMask)(unsafe.Pointer(visited + offset))
		endMask := *endsPtr
		live := endMask & *visitedPtr
		dead := endMask &^ live
		if gcManual != 0 {
			// Keep manual allocations, which are never visited.
			base := gcBlock(offset / maskSizeBytes * maskSizeBits)
			for m := dead; m != 0; m &= m - 1 {
				i := lowestBit(m)
				if (base + gcBlock(i)).header().isManual() {
					live |= 1 << i
				}
			}
			dead = endMask &^ live
		}
		*endsPtr = live
		*visitedPtr = dead
	}

	// The free ranges are free again after the collection.
	toggleFree(visitedBitmap)
	freeBytes := buildFreeRanges()

	if gcDebugVerbose {
		println("free ranges after sweep:")
		freeRangeStats(true)
	}

	return freeBytes
}

// buildFreeRanges discards and rebuilds the free ranges list. It expects the
// visited bitmap to hold the end of every free range and dead object, and the
// ends bitmap to hold the end of every live object.
func buildFreeRanges() uintptr {
	freeRanges = nil

	// Loop backwards over the heap. The blocks between a dead or free end and
	// the live end below it are free.
	var freeBlocks uintptr
	block := uintptr(endBlock)
	for {
		freeEnd := bitmapScanBackwards(visitedBitmap, block)
		if freeEnd == ^uintptr(0) {
			// There is no more free space.
			break
		}
		block = bitmapScanBackwards(endsBitmap, freeEnd)

		// This also works when block is ^uintptr(0), the start of the heap.
		freeLen := freeEnd - block
		freeBlocks += freeLen
		insertFreeRange(gcBlock(block+1).pointer(), freeLen)

		if block == ^uintptr(0) {
			break
		}
	}

	return freeBlocks * bytesPerBlock
}

// freeRangeStats returns the total number of free blocks and the length of the
// longest free range. If dump is set it also prints each range length with its
// count, and the fragmentation.
func freeRangeStats(dump bool) (free, largest uintptr) {
	for rangeWithLength := freeRanges; rangeWithLength != nil; rangeWithLength = rangeWithLength.nextLen {
		count := uintptr(1)
		for nextWithLen := rangeWithLength.nextWithLen; nextWithLen != nil; nextWithLen = nextWithLen.next {
			count++
		}
		if dump {
			println("-", uint(rangeWithLength.len), "x", uint(count))
		}
		free += rangeWithLength.len * count
		largest = rangeWithLength.len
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

// dumpHeap can be used for debugging purposes. It prints a '*' for each end
// block and a '-' for every other block, so free blocks are not shown.
func dumpHeap() {
	println("heap:")
	for block := gcBlock(0); block < endBlock; block++ {
		if *bitmapWord(endsBitmap, block)&blockBit(block) != 0 {
			print("*")
		} else {
			print("-")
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

	// Calculate the raw size of the heap.
	heapEnd := heapEnd
	heapStart := heapStart
	endsBitmap := endsBitmap
	m.Sys = uint64(heapEnd - heapStart)
	m.HeapSys = uint64(endsBitmap - heapStart)
	// TODO: should GCSys include objHeaders?
	m.GCSys = uint64(heapEnd - endsBitmap)
	m.HeapReleased = 0 // always 0, we don't currently release memory back to the OS.

	// Every allocated object has exactly one end bit.
	var liveObjects uintptr
	for offset := uintptr(0); offset < bitmapSize; offset += maskSizeBytes {
		for mask := *(*gcMask)(unsafe.Pointer(endsBitmap + offset)); mask != 0; mask &= mask - 1 {
			liveObjects++
		}
	}

	// Every block that is not free is allocated.
	freeBlocks, _ := freeRangeStats(false)
	liveBlocks := uintptr(endBlock) - freeBlocks
	liveBytes := uint64(liveBlocks * bytesPerBlock)
	m.HeapInuse = liveBytes
	m.HeapAlloc = liveBytes
	m.HeapObjects = uint64(liveObjects)
	m.Alloc = liveBytes
	m.HeapIdle = uint64(freeBlocks * bytesPerBlock)

	// Record the number of allocated objects.
	gcMallocs := gcMallocs
	m.Mallocs = gcMallocs

	// Subtract live objects from allocated objects to count freed objects.
	m.Frees = gcMallocs - uint64(liveObjects)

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

func SetFinalizer(obj interface{}, finalizer interface{}) {
	// Validate the arguments up front, like the standard library does, so misuse
	// fails fast at registration instead of corrupting state when the finalizer
	// is later invoked. reflectlite cannot inspect a func's signature, so the
	// exact func(*T) match is not checked; the closure ABI is uniform for any
	// single pointer argument, which is why callFinalizer can reinterpret it.
	if reflectlite.ValueOf(obj).Kind() != reflectlite.Pointer {
		runtimeFatal("runtime.SetFinalizer: first argument is not a pointer")
	}
	if finalizer != nil && reflectlite.ValueOf(finalizer).Kind() != reflectlite.Func {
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
		if last := blockFromAddr(addr).findEnd(); last != endBlock {
			manual = last.header().isManual()
		}
	}
	gcLock.Unlock()
	if manual && finalizer != nil {
		runtimeFatal("runtime.SetFinalizer: manual allocation")
	}

	registerFinalizer(uintptr(objPtr), finalizer)
}

// poolGCCount is the number of collections so far, for sync.Pool.
func poolGCCount() uint32 { return gcNumGC }
