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
func memCompareFloat32(x, y unsafe.Pointer, size uintptr) bool {
	return *(*float32)(x) == *(*float32)(y)
}

//go:nobounds
func memCompareFloat64(x, y unsafe.Pointer, size uintptr) bool {
	return *(*float64)(x) == *(*float64)(y)
}

//go:nobounds
func memCompareString(x, y unsafe.Pointer, size uintptr) bool {
	return *(*string)(x) == *(*string)(y)
}

func memCompareInterface(x, y unsafe.Pointer, size uintptr) bool
