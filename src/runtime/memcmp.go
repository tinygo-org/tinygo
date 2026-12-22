package runtime

import (
	"math/bits"
	"unsafe"
)

//export memcmp
func memcmp(x, y unsafe.Pointer, size uintptr) cint

func memEqualNop(x, y unsafe.Pointer, size uintptr) bool {
	return true
}

func memEqualBytes(x, y unsafe.Pointer, size uintptr) bool {
	return memcmp(x, y, size) == 0
}

func memEqualFloat32(x, y *float32, size uintptr) bool {
	return *x == *y
}

func memEqualFloat64(x, y *float64, size uintptr) bool {
	return *x == *y
}

func memEqualString(x, y *string, size uintptr) bool {
	return *x == *y
}

func memEqualInterface(x, y *any, size uintptr) bool {
	return *x == *y
}

func memIsZeroNop(x unsafe.Pointer, size uintptr) bool {
	return true
}

func memIsZeroBytes(ptr unsafe.Pointer, size uintptr) bool {
	if size == 0 {
		return true
	}

	var i uintptr
	if preferBatchCmp && size >= cmpBatchSize {
		batchEnd := size - cmpBatchSize
		switch {
		case hasFastUnaligned:
			// Check the leading and trailing bytes of the buffer.
			lead := unalignedLoad[cmpBatch](ptr)
			trail := unalignedLoad[cmpBatch](unsafe.Add(ptr, batchEnd))
			if lead|trail != 0 {
				return false
			}
			if size <= 2*cmpBatchSize {
				// The leading and trailing bytes include the whole buffer.
				return true
			}

			// Scan the middle.
			if preferStaticAligned || preferDynamicAligned {
				// Use statically aligned loads.
				// This path does have 2 disadvantages:
				//  - it may horribly confuse the compiler when the alignment isn't known
				//  - it may generate an extra comparison sometimes
				i = cmpBatchSize - (uintptr(ptr) % cmpBatchAlign)
				for {
					if *(*cmpBatch)(unsafe.Add(ptr, i)) != 0 {
						return false
					}
					i += cmpBatchSize
					if i >= batchEnd {
						break
					}
				}
			} else {
				// Use potentially unaligned loads.
				i = cmpBatchSize
				for {
					if unalignedLoad[cmpBatch](unsafe.Add(ptr, i)) != 0 {
						return false
					}
					i += cmpBatchSize
					if i >= batchEnd {
						break
					}
				}
			}

			return true

		default:
			if uintptr(ptr)%cmpBatchAlign != 0 {
				// Process byte-by-byte until ptr+i is aligned.
				skip := (-uintptr(ptr)) % cmpBatchAlign
				if skip+cmpBatchSize > size {
					// The remaining size after alignment would be less than a batch.
					// Fall back to the scalar path.
					break
				}
				for {
					if *(*byte)(unsafe.Add(ptr, i)) != 0 {
						return false
					}
					i++
					if i == skip {
						break
					}
				}
			}

			// Process with statically aligned loads.
			for {
				if *(*cmpBatch)(unsafe.Add(ptr, i)) != 0 {
					return false
				}
				i += cmpBatchSize
				if i > batchEnd {
					break
				}
			}
			if i == size {
				// The scalar code assumes i < size on entry.
				// We must handle the stop condition here.
				return true
			}
		}
	}

	// Check each byte individually.
	for {
		if *(*byte)(unsafe.Add(ptr, i)) != 0 {
			return false
		}
		i++
		if i == size {
			return true
		}
	}
}

func memIsZeroFloat32(x *float32, size uintptr) bool {
	return *x == 0
}

func memIsZeroFloat64(x *float64, size uintptr) bool {
	return *x == 0
}

func memIsZeroString(x *string, size uintptr) bool {
	return len(*x) == 0
}

func memIsZeroInterface(x *any, size uintptr) bool {
	return *x == nil
}

// preferBatchCmp on all non-AVR architectures.
const preferBatchCmp = unsafe.Alignof(unsafe.Pointer(nil)) > 1

func unalignedLoad[T any](ptr unsafe.Pointer) T {
	var tmp T
	memcpy(unsafe.Pointer(&tmp), ptr, unsafe.Sizeof(tmp))
	return tmp
}

func reverseBatchBytes(v cmpBatch) cmpBatch {
	switch cmpBatchSize {
	case 1:
		return v
	case 2:
		return cmpBatch(bits.ReverseBytes16(uint16(v)))
	case 4:
		return cmpBatch(bits.ReverseBytes32(uint32(v)))
	case 8:
		return cmpBatch(bits.ReverseBytes64(uint64(v)))
	default:
		runtimeFatal("invalid batch reversal size")
		return v
	}
}

const cmpBatchSize = unsafe.Sizeof(cmpBatch(0))
const cmpBatchAlign = unsafe.Alignof(cmpBatch(0))

type cmpBatch = uint
