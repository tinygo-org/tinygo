package runtime

import "unsafe"

func memCompareNop(x, y unsafe.Pointer, size uintptr) bool {
	return true
}

//go:nobounds
func memCompareBytes(x, y unsafe.Pointer, size uintptr) bool {
	for size > 0 {
		size--
		if *(*byte)(unsafe.Add(x, size)) != *(*byte)(unsafe.Add(y, size)) {
			return false
		}
	}
	return true
}

//go:nobounds
func memCompareFloat32(x, y *float32, size uintptr) bool {
	return *x == *y
}

//go:nobounds
func memCompareFloat64(x, y *float64, size uintptr) bool {
	return *x == *y
}

//go:nobounds
func memCompareString(x, y *string, size uintptr) bool {
	return *x == *y
}

//go:nobounds
func memCompareInterface(x, y *any, size uintptr) bool {
	return *x == *y
}

func memIsZeroNop(x unsafe.Pointer, size uintptr) bool {
	return true
}

//go:nobounds
func memIsZeroBytes(x unsafe.Pointer, size uintptr) bool {
	for size > 0 {
		size--
		if *(*byte)(unsafe.Add(x, size)) != 0 {
			return false
		}
	}
	return true
}

// memIsZeroWords is memIsZeroBytes for an x and a size that are multiples of
// the size of a uintptr.
func memIsZeroWords(x unsafe.Pointer, size uintptr) bool {
	for size > 0 {
		size -= unsafe.Sizeof(size)
		if *(*uintptr)(unsafe.Add(x, size)) != 0 {
			return false
		}
	}
	return true
}

//go:nobounds
func memIsZeroFloat32(x *float32, size uintptr) bool {
	return *x == 0
}

//go:nobounds
func memIsZeroFloat64(x *float64, size uintptr) bool {
	return *x == 0
}

//go:nobounds
func memIsZeroString(x *string, size uintptr) bool {
	return len(*x) == 0
}

//go:nobounds
func memIsZeroInterface(x *any, size uintptr) bool {
	return *x == nil
}
