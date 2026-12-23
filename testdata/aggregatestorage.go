package main

import "math"

type storageValue struct {
	data [4096]byte
	ptr  *byte
}

type blankOversized struct {
	_ [4096]byte
	x int
}

type mixedZero struct {
	s string
	f float64
	a any
	b [4]int
}

func resetStorage(value *storageValue) {
	*value = storageValue{}
}

func resetArray(value *[4096]byte) {
	*value = [4096]byte{}
}

func resetSmallArray(value *[4]byte) {
	*value = [4]byte{}
}

func copyStorage(dst, src *storageValue) {
	value := *src
	src.data[0] = 42
	*dst = value
}

func compareArray(src, other *[4096]byte) bool {
	value := *src
	same := value == *other
	src[0] = 42
	return same
}

func passStorage(value storageValue) byte {
	return value.data[0]
}

func allZero(data *[4096]byte) bool {
	for _, value := range data {
		if value != 0 {
			return false
		}
	}
	return true
}

func main() {
	var src, dst storageValue
	src.data[0] = 7
	src.data[len(src.data)-1] = 9
	src.ptr = &src.data[0]
	copyStorage(&dst, &src)
	println("copy:", dst.data[0], dst.data[len(dst.data)-1], dst.ptr == src.ptr, passStorage(dst))

	resetStorage(&dst)
	println("reset:", allZero(&dst.data), dst.ptr == nil, src.data[0], src.data[len(src.data)-1])

	resetArray(&src.data)
	println("reset array:", allZero(&src.data))

	small := [4]byte{1, 2, 3, 4}
	resetSmallArray(&small)
	println("reset small array:", small == [4]byte{})

	var a, b [4096]byte
	a[1], b[1] = 5, 5
	println("compare:", compareArray(&a, &b), a[0])

	println("zero storage:", dst == storageValue{}, src == storageValue{})

	first, last := new([1024]uintptr), new([1024]uintptr)
	println("zero words:", *first == [1024]uintptr{}, *last == [1024]uintptr{})
	first[0], last[1023] = 1, 1
	println("non-zero words:", *first == [1024]uintptr{}, *last == [1024]uintptr{})

	negZero := [8]float64{math.Copysign(0, -1)}
	nanArr := [8]float64{math.NaN()}
	println("zero floats:", negZero == [8]float64{}, nanArr == [8]float64{})

	s := "abc"
	mz := mixedZero{s: s[:0], f: math.Copysign(0, -1)}
	mzNonNil := mixedZero{a: []int{1}}
	println("zero mixed:", mz == mixedZero{}, mzNonNil == mixedZero{})

	var bo1, bo2 blankOversized
	bo1.x, bo2.x = 3, 3
	println("blank oversized:", bo1 == bo2, bo1 == blankOversized{})
}
