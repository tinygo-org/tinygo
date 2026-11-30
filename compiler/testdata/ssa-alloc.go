package main

var escaped []byte

func localCopy(src []byte) [7]byte {
	var a [7]byte
	copy(a[:], src)
	return a
}

func localSlice(src []byte) [7]byte {
	var a [7]byte
	dst := a[:]
	for i := 0; i < len(dst) && i < len(src); i++ {
		dst[i] = src[i]
	}
	return a
}

func directArray(src []byte) [7]byte {
	var a [7]byte
	for i := 0; i < len(a) && i < len(src); i++ {
		a[i] = src[i]
	}
	return a
}

func read(src []byte) byte {
	return src[0]
}

func localCall(src []byte) byte {
	var a [7]byte
	copy(a[:], src)
	return read(a[:])
}

func conditional(src []byte, enabled bool) byte {
	if enabled {
		var a [7]byte
		copy(a[:], src)
		return read(a[:])
	}
	return 0
}

func escapingSlice() []byte {
	var a [7]byte
	return a[:]
}

func save(src []byte) {
	escaped = src
}

func escapingCall() {
	var a [7]byte
	save(a[:])
}

func forward(src []byte) byte {
	return read(src)
}

func nestedCall() byte {
	var a [7]byte
	return forward(a[:])
}

func loopAllocation(src []byte, n int) byte {
	var result byte
	for i := 0; i < n; i++ {
		var a [7]byte
		copy(a[:], src)
		result ^= a[0]
	}
	return result
}

func budgetExact(src []byte) byte {
	var a, b [64]byte
	copy(a[:], src)
	copy(b[:], src)
	return a[0] ^ b[0]
}

func budgetExceeded(src []byte) byte {
	var a, b [64]byte
	var c [1]byte
	copy(a[:], src)
	copy(b[:], src)
	copy(c[:], src)
	return a[0] ^ b[0] ^ c[0]
}

func single128(src []byte) byte {
	var a [128]byte
	copy(a[:], src)
	return a[0]
}

func scalarBool(src []bool) bool {
	var a [4]bool
	copy(a[:], src)
	return a[0]
}

func scalarInt(src []int) int {
	var a [4]int
	copy(a[:], src)
	return a[0]
}

func scalarFloat(src []float64) float64 {
	var a [4]float64
	copy(a[:], src)
	return a[0]
}

func scalarComplex(src []complex128) complex128 {
	var a [4]complex128
	copy(a[:], src)
	return a[0]
}

type namedScalar uint16

func scalarNamed(src []namedScalar) namedScalar {
	var a [4]namedScalar
	copy(a[:], src)
	return a[0]
}

func pointerArray(src []*byte) *byte {
	var a [4]*byte
	copy(a[:], src)
	return a[0]
}

func stringArray(src []string) string {
	var a [4]string
	copy(a[:], src)
	return a[0]
}

func uintptrArray(src []uintptr) uintptr {
	var a [4]uintptr
	copy(a[:], src)
	return a[0]
}
