package aggregatestorage

import (
	"math"

	"github.com/tinygo-org/tinygo/testdata/languagelarge/testing"
)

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

func Test(t *testing.T) {
	check := func(name string, ok bool) {
		if !ok {
			t.Error(name)
		}
	}

	var src, dst storageValue
	src.data[0] = 7
	src.data[len(src.data)-1] = 9
	src.ptr = &src.data[0]
	copyStorage(&dst, &src)
	check("copy", dst.data[0] == 7 && dst.data[len(dst.data)-1] == 9 && dst.ptr == src.ptr && passStorage(dst) == 7)

	resetStorage(&dst)
	check("reset", allZero(&dst.data) && dst.ptr == nil)
	check("reset keeps the source", src.data[0] == 42 && src.data[len(src.data)-1] == 9)

	resetArray(&src.data)
	check("reset array", allZero(&src.data))

	small := [4]byte{1, 2, 3, 4}
	resetSmallArray(&small)
	check("reset small array", small == [4]byte{})

	var a, b [4096]byte
	a[1], b[1] = 5, 5
	check("compare", compareArray(&a, &b) && a[0] == 42)

	check("zero storage", dst == storageValue{})
	check("nonzero storage", src != storageValue{})

	negZero := [8]float64{math.Copysign(0, -1)}
	nanArr := [8]float64{math.NaN()}
	check("negative zero", negZero == [8]float64{})
	check("NaN", nanArr != [8]float64{})

	s := "abc"
	mz := mixedZero{s: s[:0], f: math.Copysign(0, -1)}
	mzNonNil := mixedZero{a: []int{1}}
	check("zero mixed", mz == mixedZero{})
	check("nonzero mixed", mzNonNil != mixedZero{})

	var bo1, bo2 blankOversized
	bo1.x, bo2.x = 3, 3
	check("blank oversized", bo1 == bo2 && bo1 != blankOversized{})
}
