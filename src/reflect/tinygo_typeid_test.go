package reflect_test

import (
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"testing"
)

type typeIDM interface{ M() int }
type typeIDN interface{ N() int }

type typeIDInt int
type typeIDPtr struct{ x int }
type typeIDSlice []int
type typeIDString string
type typeIDStruct struct{ a, b int }
type typeIDPtrInt int
type typeIDFunc func(int) int
type typeIDEmpty struct{}

func (typeIDInt) M() int     { return 1 }
func (*typeIDPtr) M() int    { return 2 }
func (typeIDSlice) M() int   { return 3 }
func (typeIDString) M() int  { return 4 }
func (typeIDStruct) M() int  { return 5 }
func (*typeIDPtrInt) M() int { return 6 }
func (typeIDFunc) M() int    { return 7 }

func (typeIDInt) N() int    { return 11 }
func (typeIDSlice) N() int  { return 13 }
func (typeIDString) N() int { return 14 }
func (typeIDStruct) N() int { return 15 }
func (typeIDEmpty) N() int  { return 18 }

func typeIDKind(x any) string {
	switch v := x.(type) {
	case typeIDM:
		return "M" + strconv.Itoa(v.M())
	case typeIDN:
		return "N" + strconv.Itoa(v.N())
	case fmt.Stringer:
		return "Stringer"
	case error:
		return "error"
	}
	return "none"
}

// TestTypeAssertTypeID type asserts to interfaces that have enough
// implementers for a type ID switch.
func TestTypeAssertTypeID(t *testing.T) {
	b := &typeIDPtr{1}
	pb := &b
	ppb := &pb
	pppb := &ppb
	f := typeIDPtrInt(1)
	intType := reflect.TypeFor[int]()
	type test struct {
		name string
		v    any
		m, n bool
		kind string
	}
	tests := []test{
		{"nil", nil, false, false, "none"},
		{"Int", typeIDInt(1), true, true, "M1"},
		{"*Ptr", b, true, false, "M2"},
		{"Slice", typeIDSlice{1}, true, true, "M3"},
		{"String", typeIDString("x"), true, true, "M4"},
		{"Struct", typeIDStruct{}, true, true, "M5"},
		{"*PtrInt", &f, true, false, "M6"},
		{"Func", typeIDFunc(func(int) int { return 0 }), true, false, "M7"},
		{"*Int", new(typeIDInt), true, true, "M1"},
		{"Ptr", typeIDPtr{}, false, false, "none"},
		{"PtrInt", f, false, false, "none"},
		{"Empty", typeIDEmpty{}, false, true, "N18"},
		{"*Empty", &typeIDEmpty{}, false, true, "N18"},
		{"**Ptr", pb, false, false, "none"},
		{"***Ptr", ppb, false, false, "none"},
		{"****Ptr", pppb, false, false, "none"},
		{"int", 1, false, false, "none"},
		{"*int", new(int), false, false, "none"},
		{"string", "s", false, false, "none"},
		{"[]int", []int{}, false, false, "none"},
		{"func()", func() {}, false, false, "none"},
		{"func(int)", func(int) {}, false, false, "none"},
		{"func(int)int", func(int) int { return 0 }, false, false, "none"},
		{"error", errors.New("e"), false, false, "error"},
		{"StructOf", reflect.New(reflect.StructOf([]reflect.StructField{{Name: "X", Type: intType}})).Elem().Interface(), false, false, "none"},
		{"FuncOf", reflect.Zero(reflect.FuncOf([]reflect.Type{reflect.TypeFor[typeIDInt](), reflect.TypeFor[typeIDPtr]()}, nil, false)).Interface(), false, false, "none"},
		{"SliceOf", reflect.MakeSlice(reflect.SliceOf(reflect.TypeFor[typeIDStruct]()), 0, 0).Interface(), false, false, "none"},
		{"MapOf", reflect.MakeMap(reflect.MapOf(reflect.TypeFor[typeIDString](), reflect.TypeFor[typeIDStruct]())).Interface(), false, false, "none"},
		{"ArrayOf", reflect.New(reflect.ArrayOf(3, reflect.TypeFor[typeIDEmpty]())).Elem().Interface(), false, false, "none"},
		{"ChanOf", reflect.MakeChan(reflect.ChanOf(reflect.BothDir, reflect.TypeFor[typeIDPtrInt]()), 0).Interface(), false, false, "none"},
		{"PointerTo(Int)", reflect.New(reflect.TypeFor[typeIDInt]()).Interface(), true, true, "M1"},
		{"PointerTo(Ptr)", reflect.New(reflect.TypeFor[typeIDPtr]()).Interface(), true, false, "M2"},
	}
	// An unnamed func type has its parameter count in the type ID byte.
	in := make([]reflect.Type, 128)
	for i := range in {
		in[i] = intType
	}
	for i := range len(in) + 1 {
		v := reflect.Zero(reflect.FuncOf(in[:i], nil, false)).Interface()
		tests = append(tests, test{"func with " + strconv.Itoa(i) + " parameters", v, false, false, "none"})
	}
	for _, test := range tests {
		if _, ok := test.v.(typeIDM); ok != test.m {
			t.Errorf("%s: implements typeIDM is %t, want %t", test.name, ok, test.m)
		}
		if _, ok := test.v.(typeIDN); ok != test.n {
			t.Errorf("%s: implements typeIDN is %t, want %t", test.name, ok, test.n)
		}
		if got := typeIDKind(test.v); got != test.kind {
			t.Errorf("%s: type switch returned %s, want %s", test.name, got, test.kind)
		}
	}
}
