//go:build gc.conservative || gc.precise

package runtime

import (
	"internal/gclayout"
	"unsafe"
)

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

// GCStackDeadFrameProbe checks that the goroutine stack scan ignores the part of
// a stack object below sp, which holds frames that have already returned.
func GCStackDeadFrameProbe() string {
	const size = 256
	stack := alloc(size, gclayout.Conservative.AsPtr())
	live := alloc(16, gclayout.NoPtrs.AsPtr())
	dead := alloc(16, gclayout.NoPtrs.AsPtr())

	// One word sits in a returned frame below sp, one in the frame above it.
	deadWord := stack
	sp := unsafe.Add(stack, size/2)
	liveWord := unsafe.Add(sp, unsafe.Sizeof(uintptr(0)))
	*(*unsafe.Pointer)(deadWord) = dead
	*(*unsafe.Pointer)(liveWord) = live

	gcLock.Lock()
	markCurrentGoroutineStack(uintptr(sp))
	markLiveStack(uintptr(sp))
	finishMark()
	liveMarked := blockFromAddr(uintptr(live)).findHead().state() == blockStateMark
	deadMarked := blockFromAddr(uintptr(dead)).findHead().state() == blockStateMark
	for _, p := range []unsafe.Pointer{stack, live, dead} {
		if head := blockFromAddr(uintptr(p)).findHead(); head.state() == blockStateMark {
			head.unmark()
		}
	}
	gcLock.Unlock()

	*(*unsafe.Pointer)(deadWord) = nil
	*(*unsafe.Pointer)(liveWord) = nil

	if !liveMarked {
		return "stack scan missed a root above sp"
	}
	if deadMarked {
		return "stack scan retained a root below sp"
	}
	return ""
}
