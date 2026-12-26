package abi_test

import (
	"internal/abi"
	"internal/reflectlite"
	"testing"
	"unsafe"
)

type namedInt int

type namedPtr *int

func TestKindOf(t *testing.T) {
	var p1 *int
	p2 := &p1
	p3 := &p2
	p4 := &p3
	p5 := &p4
	p6 := &p5
	for _, tc := range []struct {
		x    any
		want abi.Kind
	}{
		{nil, abi.Invalid},
		{false, abi.Bool},
		{int(0), abi.Int},
		{int8(0), abi.Int8},
		{int16(0), abi.Int16},
		{int32(0), abi.Int32},
		{int64(0), abi.Int64},
		{uint(0), abi.Uint},
		{uint8(0), abi.Uint8},
		{uint16(0), abi.Uint16},
		{uint32(0), abi.Uint32},
		{uint64(0), abi.Uint64},
		{uintptr(0), abi.Uintptr},
		{float32(0), abi.Float32},
		{float64(0), abi.Float64},
		{complex64(0), abi.Complex64},
		{complex128(0), abi.Complex128},
		{"", abi.String},
		{unsafe.Pointer(nil), abi.UnsafePointer},
		{make(chan int), abi.Chan},
		{[]int(nil), abi.Slice},
		{[2]int{}, abi.Array},
		{func() {}, abi.Func},
		{map[int]int(nil), abi.Map},
		{struct{ a, b int }{}, abi.Struct},
		{namedInt(0), abi.Int},
		{namedPtr(nil), abi.Pointer},
		{new(namedInt), abi.Pointer},
		{p1, abi.Pointer},
		{p2, abi.Pointer},
		{p3, abi.Pointer},
		{p4, abi.Pointer},
		{p5, abi.Pointer},
		{p6, abi.Pointer},
	} {
		if got := abi.KindOf(tc.x); got != tc.want {
			t.Errorf("KindOf(%T) = %v, want %v", tc.x, got, tc.want)
		}
		if got := reflectlite.ValueOf(tc.x).Kind(); got != tc.want {
			t.Errorf("ValueOf(%T).Kind() = %v, want %v", tc.x, got, tc.want)
		}
	}
}
