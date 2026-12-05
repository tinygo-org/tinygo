package hashmap

import (
	"math"
	"unsafe"
)

type HashFunc = func(prev Hash, ptr unsafe.Pointer, len uintptr) Hash

//go:linkname HashBytesIndirect (internal/hashmap.Hash).Bytes
func HashBytesIndirect(h Hash, ptr unsafe.Pointer, len uintptr) Hash

//go:linkname HashStringIndirect runtime.hashStringPtr
func HashStringIndirect(h Hash, ptr unsafe.Pointer, len uintptr) Hash {
	return h.String(*(*string)(ptr))
}

//go:linkname HashFloat32Indirect runtime.hashFloat32Ptr
func HashFloat32Indirect(h Hash, ptr unsafe.Pointer, len uintptr) Hash {
	return h.Float32(*(*float32)(ptr))
}

//go:linkname HashFloat64Indirect runtime.hashFloat64Ptr
func HashFloat64Indirect(h Hash, ptr unsafe.Pointer, len uintptr) Hash {
	return h.Float64(*(*float64)(ptr))
}

// String hashes a string value and returns the updated state.
// Unlike Hash.Bytes, this includes the length in the hash.
func (h Hash) String(str string) Hash {
	return h.Uintptr(uintptr(len(str))).Bytes(str)
}

// Pointer hashes a pointer address and returns the updated state.
func (h Hash) Pointer(ptr unsafe.Pointer) Hash {
	return h.Uintptr(uintptr(ptr))
}

// Uintptr hashes a pointer-sized integer and returns the updated state.
func (h Hash) Uintptr(v uintptr) Hash {
	if uint64(^uintptr(0)) <= uint64(^uint32(0)) {
		return h.Uint32(uint32(v))
	} else {
		return h.Uint64(uint64(v))
	}
}

// Float32 hashes a 32-bit floating-point value and returns the updated state.
// A negative zero produces the same hash as a positive zero.
// A NaN value produces a random hash.
func (h Hash) Float32(v float32) Hash {
	if v != v {
		// Use a random hash value for a NaN.
		return HashRand()
	}
	bits := math.Float32bits(v)
	if bits == 1<<31 {
		// Hash -0 as 0.
		bits = 0
	}
	return h.Uint32(bits)
}

// Float64 hashes a 64-bit floating-point value and returns the updated state.
// A negative zero produces the same hash as a positive zero.
// A NaN value produces a random hash.
func (h Hash) Float64(v float64) Hash {
	if v != v {
		// Use a random hash value for a NaN.
		return HashRand()
	}
	bits := math.Float64bits(v)
	if bits == 1<<63 {
		// Hash -0 as 0.
		bits = 0
	}
	return h.Uint64(bits)
}
