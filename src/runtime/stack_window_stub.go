//go:build !avr || !scheduler.tasks

package runtime

import (
	"internal/gclayout"
	"unsafe"
)

func reserveStackWindow() {}

func scanStackWindow() {}

func allocTaskStack(size uintptr) unsafe.Pointer {
	return alloc(size, gclayout.Conservative.AsPtr())
}

func freeTaskStackAlloc(addr uintptr) {
	freeTaskStack(addr)
}
