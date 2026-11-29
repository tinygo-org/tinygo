//go:build avr && scheduler.tasks

package runtime

import (
	"internal/gclayout"
	"unsafe"
)

// Goroutine stacks do not come out of the GC heap. AVR leaves only a few
// kilobytes of heap, and timer objects split it into holes smaller than one
// stack. This window is reserved at the top of RAM before the heap metadata
// is laid out.
//
// Slots are fixed size. A shrinking free-span update was miscompiled by the
// AVR backend: the address advanced and the size store was dropped, so the
// next stack was placed at the end of RAM and the following task switch hung.
const (
	stackSlotSize   = 512
	stackSlotCount  = 5
	stackWindowSize = stackSlotSize * stackSlotCount
)

type stackSpan struct {
	addr uintptr
	size uintptr
}

var (
	stackWindowBase uintptr
	stackWindowEnd  uintptr
	stackSlotUsed   [stackSlotCount]bool
	stackLive       [stackSlotCount]stackSpan
	stackLiveN      int
)

func reserveStackWindow() {
	size := uintptr(stackWindowSize)
	if heapEnd < heapStart+size+1536 {
		runtimeFatal("ram too small for goroutine stacks")
	}
	stackWindowEnd = heapEnd
	heapEnd -= size
	stackWindowBase = heapEnd
}

//go:noinline
func allocTaskStack(need uintptr) unsafe.Pointer {
	if stackWindowBase == 0 {
		return alloc(need, gclayout.Conservative.AsPtr())
	}
	if need > stackSlotSize {
		runtimeFatal("goroutine stack too big")
	}
	for i := 0; i < stackSlotCount; i++ {
		if stackSlotUsed[i] {
			continue
		}
		stackSlotUsed[i] = true
		addr := stackWindowBase + uintptr(i)*stackSlotSize
		if stackLiveN >= len(stackLive) {
			runtimeFatal("too many goroutine stacks")
		}
		stackLive[stackLiveN] = stackSpan{addr: addr, size: stackSlotSize}
		stackLiveN++
		memzero(unsafe.Pointer(addr), stackSlotSize)
		return unsafe.Pointer(addr)
	}
	runtimeFatal("goroutine stack window exhausted")
	return nil
}

//go:noinline
func freeTaskStackAlloc(addr uintptr) {
	if stackWindowBase == 0 || addr < stackWindowBase || addr >= stackWindowEnd {
		freeTaskStack(addr)
		return
	}
	slot := int((addr - stackWindowBase) / stackSlotSize)
	if slot < 0 || slot >= stackSlotCount || stackWindowBase+uintptr(slot)*stackSlotSize != addr {
		runtimeFatal("free of unknown goroutine stack")
	}
	stackSlotUsed[slot] = false
	for i := 0; i < stackLiveN; i++ {
		if stackLive[i].addr != addr {
			continue
		}
		stackLiveN--
		stackLive[i] = stackLive[stackLiveN]
		stackLive[stackLiveN] = stackSpan{}
		return
	}
}

func scanStackWindow() {
	for i := 0; i < stackLiveN; i++ {
		r := stackLive[i]
		if r.size < unsafe.Sizeof(uintptr(0)) {
			continue
		}
		markRoots(r.addr, r.addr+r.size)
	}
}
