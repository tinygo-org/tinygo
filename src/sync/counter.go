//go:build go1.28

package sync

import (
	"sync/atomic"
	"unsafe"
)

// Counter is a concurrent accumulator for int64, uint64, or float64 values.
//
// TinyGo stores the value in one word and updates it atomically.
//
// The zero Counter has value 0 and is ready for use.
// A Counter must not be copied after first use.
type Counter[T ~float64 | ~int64 | ~uint64] struct {
	bits uint64
}

// Add adds delta to the counter.
func (c *Counter[T]) Add(delta T) {
	if !isFloat[T]() {
		atomic.AddUint64(&c.bits, *(*uint64)(unsafe.Pointer(&delta)))
		return
	}
	for {
		old := atomic.LoadUint64(&c.bits)
		sum := *(*T)(unsafe.Pointer(&old)) + delta
		if atomic.CompareAndSwapUint64(&c.bits, old, *(*uint64)(unsafe.Pointer(&sum))) {
			return
		}
	}
}

// Value returns the sum of the values added to the counter.
func (c *Counter[T]) Value() T {
	v := atomic.LoadUint64(&c.bits)
	return *(*T)(unsafe.Pointer(&v))
}

func isFloat[T ~float64 | ~int64 | ~uint64]() bool {
	half := T(1)
	half /= 2
	return half != 0
}
