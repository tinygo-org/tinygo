package runtime

import "unsafe"

func memCompareNop(x, y unsafe.Pointer, size uintptr) bool {
	return true
}

func memCompareBytes(x, y unsafe.Pointer, size uintptr) bool {
	for size > 0 {
		size--
		if *(*byte)(unsafe.Add(x, size)) != *(*byte)(unsafe.Add(y, size)) {
			return false
		}
	}
	return true
}

func memCompareFloat32(x, y *float32, size uintptr) bool {
	return *x == *y
}

func memCompareFloat64(x, y *float64, size uintptr) bool {
	return *x == *y
}

func memCompareString(x, y *string, size uintptr) bool {
	return *x == *y
}

func memCompareInterface(x, y *interface{}, size uintptr) bool {
	return *x == *y
}

func memIsZeroNop(x unsafe.Pointer, size uintptr) bool {
	return true
}

func memIsZeroBytes(x unsafe.Pointer, size uintptr) bool {
	for size > 0 {
		size--
		if *(*byte)(unsafe.Add(x, size)) != 0 {
			return false
		}
	}
	return true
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

func memIsZeroInterface(x *interface{}, size uintptr) bool {
	return *x == nil
}
