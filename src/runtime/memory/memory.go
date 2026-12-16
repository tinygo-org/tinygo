// Package memory allocates memory with specific capabilities, such as memory
// that DMA can reach, on chips with several kinds of RAM.
//
// The memory is managed by the garbage collector like any other heap memory.
// It is freed when it is no longer referenced, and it may hold pointers.
package memory

import "unsafe"

// Caps is a set of memory capabilities. Bits 16 to 30 are chip specific and
// defined by package machine.
type Caps uint32

// The values must match the heap region caps in package runtime.
const (
	// DMA is memory that the general purpose DMA controllers of the chip can
	// reach.
	DMA Caps = 1 << 0

	// Retained is memory that keeps its contents in deep sleep.
	Retained Caps = 1 << 1

	// Fast is memory without wait states, such as TCM.
	Fast Caps = 1 << 2

	// NoCache is memory that the CPU does not cache, so DMA transfers need no
	// cache maintenance.
	NoCache Caps = 1 << 3

	// External is memory outside the chip, such as PSRAM.
	External Caps = 1 << 4

	// General is memory that serves ordinary allocations such as new.
	General Caps = 1 << 31
)

// New allocates a zeroed T in memory that has all the caps. With caps 0 it
// behaves like new(T). It panics if no heap region has the caps or if there
// is not enough memory in those regions.
func New[T any](caps Caps) *T {
	// The compiler replaces this call with the allocation, so it does not
	// recurse.
	return New[T](caps)
}

// MakeSlice allocates a zeroed slice of T with the given length and capacity
// in memory that has all the caps. With caps 0 it behaves like
// make([]T, len, cap). It panics like New, and like make for a bad length or
// capacity.
func MakeSlice[T any](caps Caps, len, cap int) []T {
	// The compiler replaces this call with the allocation, so it does not
	// recurse.
	return MakeSlice[T](caps, len, cap)
}

// CapsOf returns the caps of the heap memory that holds p. It returns 0 if p is
// not heap memory, for example a global, or if the garbage collector has no
// heap regions. Drivers can use it to check that a buffer is suitable for DMA.
func CapsOf(p unsafe.Pointer) Caps {
	return Caps(heapCapsOf(uintptr(p)))
}

//go:linkname heapCapsOf runtime.heapCapsOf
func heapCapsOf(ptr uintptr) uint32
