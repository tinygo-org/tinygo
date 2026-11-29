//go:build avr && scheduler.tasks

package runtime

import (
	"internal/gclayout"
	"unsafe"
)

// Goroutine stacks do not come out of the GC heap when there is room for a
// window. AVR leaves only a few kilobytes of heap, and timer objects split it
// into holes smaller than one stack. The window is reserved at the top of RAM
// before the heap metadata is laid out.
//
// The number of slots depends on RAM. A chip that cannot spare one slot and
// still keep stackWindowMinHeap of heap (an Uno or a Leonardo) gets no window.
// A stack that does not fit a slot, or that arrives when all slots are taken,
// comes from the heap as before. freeTaskStackAlloc tells the two apart by
// address.
//
// Slots are fixed size. A shrinking free-span update was miscompiled by the
// AVR backend: the address advanced and the size store was dropped, so the
// next stack was placed at the end of RAM and the following task switch hung.
const (
	stackSlotSize      = 512
	stackSlotMax       = 5
	stackWindowMinHeap = 1536
)

var (
	stackWindowBase  uintptr
	stackWindowEnd   uintptr
	stackWindowSlots int
	// Zero means the slot is free. Otherwise it is how many bytes from the
	// slot base the GC should scan. The rest of the slot is not a stack.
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
