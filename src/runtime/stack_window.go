//go:build avr && scheduler.tasks

package runtime

import (
	"internal/gclayout"
	"unsafe"
)

// Goroutine stacks come from fixed slots at the top of RAM when RAM can spare them.
// Timer objects otherwise split the small AVR heap into holes smaller than one stack.
const (
	stackSlotSize      = 512
	stackSlotMax       = 5
	stackWindowMinHeap = 1536
)

var (
	stackWindowBase  uintptr
	stackWindowEnd   uintptr
	stackWindowSlots int
	// Bytes from the slot base that the GC scans. Zero means the slot is free.
	stackSlotLive [stackSlotMax]uintptr
)

func reserveStackWindow() {
	if heapEnd < heapStart+stackWindowMinHeap+stackSlotSize {
		return
	}
	slots := int((heapEnd - heapStart - stackWindowMinHeap) / stackSlotSize)
	if slots > stackSlotMax {
		slots = stackSlotMax
	}
	stackWindowSlots = slots
	stackWindowEnd = heapEnd
	heapEnd -= uintptr(slots) * stackSlotSize
	stackWindowBase = heapEnd
}

//go:noinline
func allocTaskStack(need uintptr) unsafe.Pointer {
	if need <= stackSlotSize {
		for i := 0; i < stackWindowSlots; i++ {
			if stackSlotLive[i] != 0 {
				continue
			}
			addr := stackWindowBase + uintptr(i)*stackSlotSize
			// Publish the size only after the bytes the GC will scan are clear.
			memzero(unsafe.Pointer(addr), need)
			stackSlotLive[i] = need
			return unsafe.Pointer(addr)
		}
	}
	return alloc(need, gclayout.Conservative.AsPtr())
}

//go:noinline
func freeTaskStackAlloc(addr uintptr) {
	if stackWindowSlots == 0 || addr < stackWindowBase || addr >= stackWindowEnd {
		freeTaskStack(addr)
		return
	}
	slot := int((addr - stackWindowBase) / stackSlotSize)
	if stackWindowBase+uintptr(slot)*stackSlotSize != addr || stackSlotLive[slot] == 0 {
		runtimeFatal("free of unknown goroutine stack")
	}
	stackSlotLive[slot] = 0
}

func scanStackWindow() {
	for i := 0; i < stackWindowSlots; i++ {
		n := stackSlotLive[i]
		if n < unsafe.Sizeof(uintptr(0)) {
			continue
		}
		addr := stackWindowBase + uintptr(i)*stackSlotSize
		markRoots(addr, addr+n)
	}
}
