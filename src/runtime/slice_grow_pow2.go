//go:build baremetal || gc.leaking

package runtime

import (
	"math/bits"
	"unsafe"
)

// nextSliceCap returns the next power of two above newLen. Slower growth
// fragments a small heap, and the leaking collector keeps every old copy,
// so both do better with doubling.
func nextSliceCap(newLen, oldCap uintptr) uintptr {
	newCap := uintptr(1) << bits.Len(uint(newLen))
	if unsafe.Sizeof(uintptr(0)) == 2 && newCap < newLen {
		return newLen
	}
	return newCap
}
