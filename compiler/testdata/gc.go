package main

var (
	scalar1 *byte
	scalar2 *int32
	scalar3 *int64
	scalar4 *float32

	array1 *[3]byte
	array2 *[71]byte
	array3 *[3]*byte

	struct1 *struct{}
	struct2 *struct {
		x int
		y int
	}
	struct3 *struct {
		x *byte
		y [60]uintptr
		z *byte
	}
	struct4 *struct {
		x *byte
		y [61]uintptr
	}
	struct5 *struct {
		x *byte
		y [30]uintptr
	}

	slice1 []byte
	slice2 []*int
	slice3 [][]byte
)

func newScalar() {
	scalar1 = new(byte)
	scalar2 = new(int32)
	scalar3 = new(int64)
	scalar4 = new(float32)
}

func newArray() {
	array1 = new([3]byte)
	array2 = new([71]byte)
	array3 = new([3]*byte)
}

func newStruct() {
	struct1 = new(struct{})
	struct2 = new(struct {
		x int
		y int
	})
	struct3 = new(struct {
		x *byte
		y [60]uintptr
		z *byte
	})
	struct4 = new(struct {
		x *byte
		y [61]uintptr
	})
	struct5 = new(struct {
		x *byte
		y [30]uintptr
	})
}

func newFuncValue() *func() {
	return new(func())
}

func makeSlice() {
	slice1 = make([]byte, 5)
	slice2 = make([]*int, 5)
	slice3 = make([][]byte, 5)
}

func makeInterface(v complex128) interface{} {
	return v // always stored in an allocation
}

func mapLookup(m map[int]*int) *int {
	return m[0]
}

func mapLookupCommaOk(m map[int]*int) (*int, bool) {
	p, ok := m[0]
	return p, ok
}

type pointerPair struct {
	p *int
	n int
}

func typeAssert(v interface{}) *int {
	return v.(pointerPair).p
}

func typeAssertCommaOk(v interface{}) (pointerPair, bool) {
	x, ok := v.(pointerPair)
	return x, ok
}

type hugeBox struct {
	p   *int
	pad [64]int
}

func typeAssertHugeField(v any) *int {
	return v.(hugeBox).p
}

type hugeArray [65]*int

func typeAssertHugeIndex(v any, i int) *int {
	return v.(hugeArray)[i]
}

func hugeTuple() (*int, [65]int)

func extractHugeTuple() *int {
	p, _ := hugeTuple()
	return p
}

type hugePointers [65]*int

func (h hugePointers) first() *int {
	return h[0]
}

func boundHuge(h hugePointers) func() *int {
	return h.first
}

func rangeHugeMap(m map[int]hugePointers) *int {
	for _, v := range m {
		return v[0]
	}
	return nil
}
