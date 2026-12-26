// Copyright 2023 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package reflect_test

import (
	"reflect"
	"runtime"
	"strings"
	"testing"
	"unsafe"
)

func TestLongStructTags(t *testing.T) {
	typ := reflect.TypeOf(struct {
		Empty int
		Short int `x`
		At127 int `1234567890123456789012345678901234567890123456789012345678901234567890123456789012345678901234567890123456789012345678901234567`
		At128 int `12345678901234567890123456789012345678901234567890123456789012345678901234567890123456789012345678901234567890123456789012345678`
		At255 int `123456789012345678901234567890123456789012345678901234567890123456789012345678901234567890123456789012345678901234567890123456789012345678901234567890123456789012345678901234567890123456789012345678901234567890123456789012345678901234567890123456789012345`
		At256 int `1234567890123456789012345678901234567890123456789012345678901234567890123456789012345678901234567890123456789012345678901234567890123456789012345678901234567890123456789012345678901234567890123456789012345678901234567890123456789012345678901234567890123456`
	}{})
	for i, length := range []int{0, 1, 127, 128, 255, 256} {
		want := (strings.Repeat("1234567890", 26))[:length]
		if length == 1 {
			want = "x"
		}
		field := typ.Field(i)
		t.Run(field.Name, func(t *testing.T) {
			if got := string(field.Tag); got != want {
				t.Errorf("Field(%d).Tag has length %d, want %d", i, len(got), length)
			}
			byName, ok := typ.FieldByName(field.Name)
			if !ok || string(byName.Tag) != want {
				t.Error("FieldByName returned an incorrect tag")
			}
			byFunc, ok := typ.FieldByNameFunc(func(name string) bool { return name == field.Name })
			if !ok || string(byFunc.Tag) != want {
				t.Error("FieldByNameFunc returned an incorrect tag")
			}
			if length != 0 && !strings.Contains(typ.String(), string(field.Tag)) {
				t.Error("Type.String omitted the tag")
			}
		})
	}
}

func TestTypeFieldByIndexEmpty(t *testing.T) {
	type item struct {
		A string `json:"a"`
	}
	for _, typ := range []reflect.Type{
		reflect.TypeFor[item](),
		reflect.TypeFor[struct{}](),
	} {
		t.Run(typ.String(), func(t *testing.T) {
			for _, test := range []struct {
				name  string
				index []int
			}{
				{"nil", nil},
				{"empty", []int{}},
			} {
				t.Run(test.name, func(t *testing.T) {
					field := typ.FieldByIndex(test.index)
					if field.Type != typ {
						t.Fatal("FieldByIndex returned a different type")
					}
					if got := field.Type.Kind(); got != reflect.Struct {
						t.Fatalf("unexpected field kind: got %v want %v", got, reflect.Struct)
					}
					if want := (reflect.StructField{Type: typ}); !reflect.DeepEqual(field, want) {
						t.Fatalf("unexpected field result\ngot %#v\nwant %#v", field, want)
					}
				})
			}
		})
	}
}

func TestTypeFieldByIndexFields(t *testing.T) {
	type fields struct {
		Pad    byte
		Name   string `json:"name"`
		hidden int
	}
	typ := reflect.TypeFor[fields]()
	embedded := reflect.TypeFor[struct {
		Pad byte
		fields
	}]()
	pointer := reflect.TypeFor[struct {
		Pad byte
		*fields
	}]()
	for _, test := range []struct {
		name  string
		typ   reflect.Type
		index []int
		want  reflect.StructField
	}{
		{"direct", typ, []int{1}, typ.Field(1)},
		{"unexported", typ, []int{2}, typ.Field(2)},
		{"embedded", embedded, []int{1}, embedded.Field(1)},
		{"promoted", embedded, []int{1, 1}, typ.Field(1)},
		{"pointer", pointer, []int{1}, pointer.Field(1)},
		{"pointer-promoted", pointer, []int{1, 1}, typ.Field(1)},
	} {
		t.Run(test.name, func(t *testing.T) {
			field := test.typ.FieldByIndex(test.index)
			if field.Type != test.want.Type {
				t.Fatal("FieldByIndex returned a different type")
			}
			if got, want := field.Type.Kind(), test.want.Type.Kind(); got != want {
				t.Fatalf("unexpected field kind: got %v want %v", got, want)
			}
			field.Index = test.want.Index
			if !reflect.DeepEqual(field, test.want) {
				t.Fatalf("unexpected field result\ngot %#v\nwant %#v", field, test.want)
			}
		})
	}
}

func TestTypeFieldByIndexNonStruct(t *testing.T) {
	if runtime.GOARCH == "wasm" {
		t.Log("recover is not supported on wasm")
		return
	}

	type item struct {
		A string
	}
	for _, typ := range []reflect.Type{
		reflect.TypeFor[int](),
		reflect.TypeFor[*item](),
	} {
		t.Run(typ.String(), func(t *testing.T) {
			for _, test := range []struct {
				name  string
				index []int
			}{
				{"nil", nil},
				{"empty", []int{}},
				{"field", []int{0}},
			} {
				t.Run(test.name, func(t *testing.T) {
					defer func() { recover() }()
					typ.FieldByIndex(test.index)
					t.Fatal("FieldByIndex did not panic")
				})
			}
		})
	}
}

func checkConstructedType[T any](t *testing.T, value reflect.Value) {
	t.Helper()
	if _, ok := value.Interface().(T); !ok {
		t.Fatalf("constructed %v failed a concrete type assertion", value.Type())
	}
	switch value.Interface().(type) {
	case T:
	default:
		t.Fatalf("constructed %v failed a type switch", value.Type())
	}
}

type StructOfEmbedded struct {
	Value int
}

type StructOfEmbeddedWithMethod struct{}

func (StructOfEmbeddedWithMethod) Method() int { return 42 }

type structOfMethod interface {
	Method() int
}

type structOfStaticMethod[T any] struct{ value int }

func (v structOfStaticMethod[T]) Method() int { return v.value }

type StructOfEmbeddedInterface interface {
	Method() int
}

type StructOfEmbeddedSetter interface{ Set(int) }

//go:noinline
func callStructOfMethod(v structOfMethod) int { return v.Method() }

type StructOfWideInterface interface {
	Wide([248]byte, [249]byte, [250]byte, [249]byte, [3]byte) int
}

//go:noinline
func callStructOfWideInterface(v StructOfWideInterface) int {
	return v.Wide([248]byte{}, [249]byte{}, [250]byte{}, [249]byte{}, [3]byte{})
}

func TestStructOfWideInterface(t *testing.T) {
	typ := reflect.StructOf([]reflect.StructField{{
		Name: "StructOfWideInterface", Type: reflect.TypeFor[StructOfWideInterface](), Anonymous: true,
	}})
	value := reflect.New(typ).Elem().Interface().(StructOfWideInterface)
	defer func() {
		if recover() == nil {
			t.Error("implementation of embedded nil interface unexpectedly returned")
		}
	}()
	callStructOfWideInterface(value)
}

type StructOfEmbeddedPointer struct {
	Value int
}

func (v *StructOfEmbeddedPointer) Method() int { return v.Value }
func (v *StructOfEmbeddedPointer) Set(value int) {
	v.Value = value
}

type structOfSetter interface {
	Set(int)
}

type StructOfPair [2]uintptr

type StructOfEmbeddedABI struct {
	Base int
}

func (v StructOfEmbeddedABI) Mix(a byte, b int, pair StructOfPair, text string) (byte, int, StructOfPair, string) {
	return a, v.Base + b, pair, text
}

func (v StructOfEmbeddedABI) Sum(values ...int) int {
	total := v.Base
	for _, value := range values {
		total += value
	}
	return total
}

type structOfABI interface {
	Mix(byte, int, StructOfPair, string) (byte, int, StructOfPair, string)
	Sum(...int) int
}

type StructOfWideMethod struct {
	Base int
}

func (v StructOfWideMethod) Wide(a, b, c, d [249]byte, e [3]byte) int {
	return v.Base + int(a[248]) + int(b[248]) + int(c[248]) + int(d[248]) + int(e[2])
}

func TestStructOfWideMethod(t *testing.T) {
	typ := reflect.StructOf([]reflect.StructField{{
		Name:      "StructOfWideMethod",
		Type:      reflect.TypeFor[StructOfWideMethod](),
		Anonymous: true,
	}})
	v := reflect.New(typ).Elem()
	v.Field(0).Set(reflect.ValueOf(StructOfWideMethod{Base: 1}))
	m := v.Interface().(interface {
		Wide([249]byte, [249]byte, [249]byte, [249]byte, [3]byte) int
	})
	a, b, c, d, e := [249]byte{248: 2}, [249]byte{248: 3}, [249]byte{248: 4}, [249]byte{248: 5}, [3]byte{2: 27}
	if got := m.Wide(a, b, c, d, e); got != 42 {
		t.Fatalf("interface Wide returned %d, want 42", got)
	}
	bound := v.MethodByName("Wide").Interface().(func([249]byte, [249]byte, [249]byte, [249]byte, [3]byte) int)
	if got := bound(a, b, c, d, e); got != 42 {
		t.Fatalf("bound Wide returned %d, want 42", got)
	}
}

func TestArrayOfRuntimeConstruction(t *testing.T) {
	type elem struct {
		Value *int
	}

	elemType := reflect.TypeFor[elem]()
	compiledType := reflect.TypeFor[[3]elem]()
	if got := reflect.ArrayOf(3, elemType); got != compiledType {
		t.Fatalf("ArrayOf(3, elem) = %v, want existing type %v", got, compiledType)
	}

	arrayType := reflect.ArrayOf(4, elemType)
	if got, want := arrayType.String(), "[4]reflect_test.elem"; got != want {
		t.Fatalf("ArrayOf(4, elem).String() = %q, want %q", got, want)
	}
	if got := arrayType.Kind(); got != reflect.Array {
		t.Fatalf("ArrayOf(4, elem).Kind() = %v, want %v", got, reflect.Array)
	}
	if got := arrayType.Len(); got != 4 {
		t.Fatalf("ArrayOf(4, elem).Len() = %d, want 4", got)
	}
	if got := arrayType.Elem(); got != elemType {
		t.Fatalf("ArrayOf(4, elem).Elem() = %v, want %v", got, elemType)
	}
	if got := reflect.ArrayOf(4, elemType); got != arrayType {
		t.Fatalf("second ArrayOf(4, elem) = %v, want %v", got, arrayType)
	}
	if got := reflect.PointerTo(arrayType).Elem(); got != arrayType {
		t.Fatalf("PointerTo(ArrayOf(4, elem)).Elem() = %v, want %v", got, arrayType)
	}

	value := 42
	array := reflect.New(arrayType).Elem()
	array.Index(0).Field(0).Set(reflect.ValueOf(&value))
	runtime.GC()
	if got := array.Index(0).Field(0).Elem().Int(); got != int64(value) {
		t.Fatalf("array element after GC = %d, want %d", got, value)
	}
	checkConstructedType[[4]elem](t, array)
	checkConstructedType[*[4]elem](t, array.Addr())

	checkPanic := func(name string, fn func()) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Errorf("%s did not panic", name)
			}
		}()
		fn()
	}
	checkPanic("negative ArrayOf length", func() {
		reflect.ArrayOf(-1, elemType)
	})
	checkPanic("overflowing ArrayOf size", func() {
		reflect.ArrayOf(int(^uint(0)>>1), reflect.TypeFor[int]())
	})
}

func TestChanOfRuntimeConstruction(t *testing.T) {
	type elem int

	elemType := reflect.TypeFor[elem]()
	compiledTypes := []struct {
		dir  reflect.ChanDir
		want reflect.Type
	}{
		{reflect.RecvDir, reflect.TypeFor[<-chan elem]()},
		{reflect.SendDir, reflect.TypeFor[chan<- elem]()},
		{reflect.BothDir, reflect.TypeFor[chan elem]()},
	}
	for _, test := range compiledTypes {
		if got := reflect.ChanOf(test.dir, elemType); got != test.want {
			t.Errorf("ChanOf(%v, elem) = %v, want existing type %v", test.dir, got, test.want)
		}
	}

	dynamicElemType := reflect.ArrayOf(3, reflect.TypeFor[uint8]())
	dynamicTypes := []struct {
		dir  reflect.ChanDir
		name string
	}{
		{reflect.RecvDir, "<-chan [3]uint8"},
		{reflect.SendDir, "chan<- [3]uint8"},
		{reflect.BothDir, "chan [3]uint8"},
	}
	var chanType reflect.Type
	for _, test := range dynamicTypes {
		typ := reflect.ChanOf(test.dir, dynamicElemType)
		if got := typ.String(); got != test.name {
			t.Errorf("ChanOf(%v, [3]uint8).String() = %q, want %q", test.dir, got, test.name)
		}
		if got := typ.ChanDir(); got != test.dir {
			t.Errorf("ChanOf(%v, [3]uint8).ChanDir() = %v", test.dir, got)
		}
		if got := typ.Elem(); got != dynamicElemType {
			t.Errorf("ChanOf(%v, [3]uint8).Elem() = %v, want %v", test.dir, got, dynamicElemType)
		}
		if got := reflect.ChanOf(test.dir, dynamicElemType); got != typ {
			t.Errorf("second ChanOf(%v, [3]uint8) = %v, want %v", test.dir, got, typ)
		}
		if test.dir == reflect.BothDir {
			chanType = typ
		}
	}
	if got := chanType.Kind(); got != reflect.Chan {
		t.Fatalf("ChanOf(BothDir, [3]uint8).Kind() = %v, want %v", got, reflect.Chan)
	}
	if !chanType.Comparable() {
		t.Fatal("ChanOf(BothDir, [3]uint8).Comparable() = false, want true")
	}
	if got := reflect.PointerTo(chanType).Elem(); got != chanType {
		t.Fatalf("PointerTo(ChanOf(BothDir, [3]uint8)).Elem() = %v, want %v", got, chanType)
	}
	channel := reflect.MakeChan(chanType, 3)
	if got := channel.Cap(); got != 3 {
		t.Fatalf("MakeChan(ChanOf(BothDir, [3]uint8), 3).Cap() = %d, want 3", got)
	}
	checkConstructedType[chan [3]uint8](t, channel)
	channelMap := reflect.MakeMap(reflect.MapOf(chanType, reflect.TypeFor[int]()))
	channelMap.SetMapIndex(channel, reflect.ValueOf(42))
	if got := channelMap.MapIndex(channel).Int(); got != 42 {
		t.Fatalf("map value with dynamic channel key = %d, want 42", got)
	}

	checkPanic := func(name string, fn func()) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Errorf("%s did not panic", name)
			}
		}()
		fn()
	}
	checkPanic("invalid ChanDir", func() {
		reflect.ChanOf(0, elemType)
	})
	checkPanic("oversized channel element", func() {
		reflect.ChanOf(reflect.BothDir, reflect.TypeFor[[65536]byte]())
	})
}

func TestMapOfRuntimeConstruction(t *testing.T) {
	type key string
	type elem float64

	keyType := reflect.TypeFor[key]()
	elemType := reflect.TypeFor[elem]()
	compiledType := reflect.TypeFor[map[key]elem]()
	mapType := reflect.MapOf(keyType, elemType)
	if mapType != compiledType {
		t.Fatalf("MapOf(key, elem) = %v, want existing type %v", mapType, compiledType)
	}
	if got, want := mapType.String(), "map[reflect_test.key]reflect_test.elem"; got != want {
		t.Fatalf("MapOf(key, elem).String() = %q, want %q", got, want)
	}
	if got := mapType.Key(); got != keyType {
		t.Fatalf("MapOf(key, elem).Key() = %v, want %v", got, keyType)
	}
	if got := mapType.Elem(); got != elemType {
		t.Fatalf("MapOf(key, elem).Elem() = %v, want %v", got, elemType)
	}
	if got := reflect.MapOf(keyType, elemType); got != mapType {
		t.Fatalf("second MapOf(key, elem) = %v, want %v", got, mapType)
	}

	m := reflect.MakeMap(mapType)
	m.SetMapIndex(reflect.ValueOf(key("a")), reflect.ValueOf(elem(1)))
	runtime.GC()
	if got := m.MapIndex(reflect.ValueOf(key("a"))).Float(); got != 1 {
		t.Fatalf("constructed map value = %v, want 1", got)
	}

	pointerType := reflect.TypeFor[*int]()
	pointerMap := reflect.MakeMap(reflect.MapOf(pointerType, pointerType))
	keyPointer := new(int)
	valuePointer := new(int)
	*valuePointer = 42
	pointerMap.SetMapIndex(reflect.ValueOf(keyPointer), reflect.ValueOf(valuePointer))
	runtime.GC()
	if got := pointerMap.MapIndex(reflect.ValueOf(keyPointer)).Elem().Int(); got != 42 {
		t.Fatalf("pointer map element after GC = %d, want 42", got)
	}

	type assertionElem uint32
	assertionType := reflect.TypeFor[assertionElem]()
	checkConstructedType[map[assertionElem]assertionElem](t,
		reflect.MakeMap(reflect.MapOf(assertionType, assertionType)))

	defer func() {
		if recover() == nil {
			t.Fatal("MapOf accepted an invalid key type")
		}
	}()
	reflect.MapOf(reflect.TypeFor[func()](), reflect.TypeFor[bool]())
}

func TestFunctionSignatureIdentity(t *testing.T) {
	tests := []struct {
		typ      reflect.Type
		name     string
		variadic bool
	}{
		{reflect.TypeFor[func([]int)](), "func([]int)", false},
		{reflect.TypeFor[func(...int)](), "func(...int)", true},
		{reflect.TypeFor[func(...string)](), "func(...string)", true},
		{reflect.TypeFor[func([]string)](), "func([]string)", false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.typ.String() != test.name || test.typ.IsVariadic() != test.variadic {
				t.Errorf("signature = %v, variadic %v; want %s, variadic %v",
					test.typ, test.typ.IsVariadic(), test.name, test.variadic)
			}
			if test.typ.NumIn() != 1 || test.typ.NumOut() != 0 {
				t.Fatal("function signature counts changed")
			}
		})
	}
	if tests[0].typ == tests[1].typ || tests[2].typ == tests[3].typ {
		t.Fatal("fixed and variadic functions have the same type")
	}
}

func TestFunctionResultCount(t *testing.T) {
	type manyResults func() (
		int, int, int, int, int, int, int, int,
		int, int, int, int, int, int, int, int,
		int, int, int, int, int, int, int, int,
		int, int, int, int, int, int, int, int,
		int, int, int, int, int, int, int, int,
		int, int, int, int, int, int, int, int,
		int, int, int, int, int, int, int, int,
		int, int, int, int, int, int, int, int,
		int, int, int, int, int, int, int, int,
		int, int, int, int, int, int, int, int,
		int, int, int, int, int, int, int, int,
		int, int, int, int, int, int, int, int,
		int, int, int, int, int, int, int, int,
		int, int, int, int, int, int, int, int,
		int, int, int, int, int, int, int, int,
		int, int, int, int, int, int, int, int,
	)
	type manyVariadicResults func(...int) (
		int, int, int, int, int, int, int, int,
		int, int, int, int, int, int, int, int,
		int, int, int, int, int, int, int, int,
		int, int, int, int, int, int, int, int,
		int, int, int, int, int, int, int, int,
		int, int, int, int, int, int, int, int,
		int, int, int, int, int, int, int, int,
		int, int, int, int, int, int, int, int,
		int, int, int, int, int, int, int, int,
		int, int, int, int, int, int, int, int,
		int, int, int, int, int, int, int, int,
		int, int, int, int, int, int, int, int,
		int, int, int, int, int, int, int, int,
		int, int, int, int, int, int, int, int,
		int, int, int, int, int, int, int, int,
		int, int, int, int, int, int, int, int,
	)
	for i, typ := range []reflect.Type{reflect.TypeFor[manyResults](), reflect.TypeFor[manyVariadicResults]()} {
		if typ.NumIn() != i || typ.NumOut() != 128 || typ.IsVariadic() != (i != 0) {
			t.Fatalf("function %v has %d inputs, %d outputs, variadic %v", typ, typ.NumIn(), typ.NumOut(), typ.IsVariadic())
		}
		for n := 0; n < typ.NumOut(); n++ {
			if got := typ.Out(n); got != reflect.TypeFor[int]() {
				t.Fatalf("Out(%d) = %v, want int", n, got)
			}
		}
	}
}

func TestTinyGoTypeFor(t *testing.T) {
	type (
		mystring string
		myiface  any
	)

	testcases := []struct {
		wantFrom any
		got      reflect.Type
	}{
		{new(int), reflect.TypeFor[int]()},
		{new(int64), reflect.TypeFor[int64]()},
		{new(string), reflect.TypeFor[string]()},
		{new(mystring), reflect.TypeFor[mystring]()},
		{new(any), reflect.TypeFor[any]()},
		{new(myiface), reflect.TypeFor[myiface]()},
	}
	for _, tc := range testcases {
		want := reflect.ValueOf(tc.wantFrom).Elem().Type()
		if want != tc.got {
			t.Errorf("unexpected reflect.Type: got %v; want %v", tc.got, want)
		}
	}
}
func TestElemOfNamedMultiPointer(t *testing.T) {
	type recursive ***recursive

	tests := []struct {
		typ  reflect.Type
		want reflect.Type
	}{
		{reflect.TypeFor[recursive](), reflect.TypeFor[**recursive]()},
		{reflect.TypeFor[**recursive](), reflect.TypeFor[*recursive]()},
		{reflect.TypeFor[*recursive](), reflect.TypeFor[recursive]()},
	}
	for _, test := range tests {
		if got := test.typ.Elem(); got != test.want {
			t.Errorf("%v.Elem() = %v; want %v", test.typ, got, test.want)
		}
	}
}

func TestReflectedPointerTypeAssertions(t *testing.T) {
	type named uint32

	value := reflect.New(reflect.TypeFor[int]()).Interface()
	if _, ok := value.(*int); !ok {
		t.Fatalf("constructed %T failed a type assertion", value)
	}

	pointer := reflect.New(reflect.TypeFor[named]())
	value = pointer.Interface()
	if _, ok := value.(*named); !ok {
		t.Fatalf("constructed %T failed a type assertion", value)
	}

	value = reflect.New(pointer.Type()).Interface()
	if _, ok := value.(**named); !ok {
		t.Fatalf("constructed %T failed a type assertion", value)
	}

	value = reflect.New(reflect.TypeFor[****named]()).Interface()
	if _, ok := value.(*****named); !ok {
		t.Errorf("constructed %T failed a type assertion", value)
	}

	value = reflect.New(reflect.TypeFor[*****named]()).Interface()
	if _, ok := value.(******named); !ok {
		t.Errorf("constructed %T failed a type assertion", value)
	}
}

func TestSliceOfRuntimeConstruction(t *testing.T) {
	type compiledElem int
	compiledType := reflect.TypeFor[[]compiledElem]()
	if got := reflect.SliceOf(reflect.TypeFor[compiledElem]()); got != compiledType {
		t.Fatalf("SliceOf(compiledElem) = %v, want existing type %v", got, compiledType)
	}

	type elem struct {
		Value *int
	}

	elemType := reflect.TypeFor[elem]()
	sliceType := reflect.SliceOf(elemType)
	if got, want := sliceType.String(), "[]reflect_test.elem"; got != want {
		t.Fatalf("SliceOf(elem).String() = %q, want %q", got, want)
	}
	if got := sliceType.Kind(); got != reflect.Slice {
		t.Fatalf("SliceOf(elem).Kind() = %v, want %v", got, reflect.Slice)
	}
	if got := sliceType.Elem(); got != elemType {
		t.Fatalf("SliceOf(elem).Elem() = %v, want %v", got, elemType)
	}
	if got := reflect.SliceOf(elemType); got != sliceType {
		t.Fatalf("second SliceOf(elem) = %v, want %v", got, sliceType)
	}
	if got := reflect.PointerTo(sliceType).Elem(); got != sliceType {
		t.Fatalf("PointerTo(SliceOf(elem)).Elem() = %v, want %v", got, sliceType)
	}

	value := 42
	slice := reflect.MakeSlice(sliceType, 1, 1)
	slice.Index(0).Field(0).Set(reflect.ValueOf(&value))
	checkConstructedType[[]elem](t, slice)
	runtime.GC()
	if got := slice.Index(0).Field(0).Elem().Int(); got != int64(value) {
		t.Fatalf("slice element after GC = %d, want %d", got, value)
	}
}

func TestStructOfFieldPanicOrder(t *testing.T) {
	intType := reflect.TypeFor[int]()
	for _, tc := range []struct {
		name   string
		fields []reflect.StructField
		want   string
	}{
		{"empty name before nil type", []reflect.StructField{{}}, "reflect.StructOf: field 0 has no name"},
		{"invalid name before nil type", []reflect.StructField{{Name: "1"}}, "reflect.StructOf: field 0 has invalid name"},
		{"nil type before PkgPath", []reflect.StructField{{Name: "a"}}, "reflect.StructOf: field 0 has no type"},
		{"nil type before next field", []reflect.StructField{{Name: "A"}, {Name: "1"}}, "reflect.StructOf: field 0 has no type"},
		{"PkgPath before next field", []reflect.StructField{{Name: "a", Type: intType}, {Name: "1"}}, `reflect.StructOf: field "a" is unexported but missing PkgPath`},
		{"Unicode name", []reflect.StructField{{Name: "É٣", Type: intType}, {Name: "É-", Type: intType}}, "reflect.StructOf: field 1 has invalid name"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer func() {
				if got := recover(); got != tc.want {
					t.Errorf("StructOf panicked with %v, want %s", got, tc.want)
				}
			}()
			reflect.StructOf(tc.fields)
		})
	}
}

func TestStructOfLongTags(t *testing.T) {
	uint64Type := reflect.TypeFor[uint64]()
	for _, length := range []int{0, 1, 127, 128, 255, 256, 16383, 16384} {
		tag := reflect.StructTag(strings.Repeat("x", length))
		fields := []reflect.StructField{{Name: "Field", Type: uint64Type, Tag: tag}}
		typ := reflect.StructOf(fields)
		if got := typ.Field(0).Tag; got != tag {
			t.Errorf("Field tag has length %d, want %d", len(got), length)
		}
		field, ok := typ.FieldByName("Field")
		if !ok || field.Tag != tag {
			t.Errorf("FieldByName returned an incorrect tag of length %d", length)
		}
		field, ok = typ.FieldByNameFunc(func(name string) bool { return name == "Field" })
		if !ok || field.Tag != tag {
			t.Errorf("FieldByNameFunc returned an incorrect tag of length %d", length)
		}
		if length != 0 && !strings.Contains(typ.String(), `"`+string(tag)+`"`) {
			t.Errorf("Type.String omitted the tag of length %d", length)
		}
		if reflect.StructOf(fields) != typ {
			t.Errorf("StructOf did not reuse the type with tag of length %d", length)
		}
		fields[0].Tag += "y"
		if reflect.StructOf(fields) == typ {
			t.Errorf("StructOf conflated different tags of length %d", length)
		}
	}
	compiled := reflect.TypeOf(struct {
		Field uint64 `1234567890123456789012345678901234567890123456789012345678901234567890123456789012345678901234567890123456789012345678901234567890123456789012345678901234567890123456789012345678901234567890123456789012345678901234567890123456789012345678901234567890123456`
	}{})
	if got := reflect.StructOf([]reflect.StructField{compiled.Field(0)}); got != compiled {
		t.Fatal("StructOf did not reuse the compiled type with a long tag")
	}
	tag := reflect.StructTag(`json:"` + strings.Repeat("x", 256) + `"`)
	typ := reflect.StructOf([]reflect.StructField{{Name: "Field", Type: uint64Type, Tag: tag}})
	if got := typ.Field(0).Tag.Get("json"); got != strings.Repeat("x", 256) {
		t.Fatal("StructTag.Get returned an incorrect long value")
	}
}

type funcOfNamed int

func TestFuncOfType(t *testing.T) {
	tests := []struct {
		in       []reflect.Type
		out      []reflect.Type
		variadic bool
		want     reflect.Type
	}{
		{want: reflect.TypeFor[func()]()},
		{
			in:   []reflect.Type{reflect.TypeFor[funcOfNamed]()},
			want: reflect.TypeFor[func(funcOfNamed)](),
		},
		{
			in:       []reflect.Type{reflect.TypeFor[[]int]()},
			variadic: true,
			want:     reflect.TypeFor[func(...int)](),
		},
		{
			in:   []reflect.Type{reflect.TypeFor[int]()},
			out:  []reflect.Type{reflect.TypeFor[bool](), reflect.TypeFor[string]()},
			want: reflect.TypeFor[func(int) (bool, string)](),
		},
	}

	for _, test := range tests {
		got := reflect.FuncOf(test.in, test.out, test.variadic)
		if got != test.want {
			t.Errorf("FuncOf(%v, %v, %v) = %v, want %v", test.in, test.out, test.variadic, got, test.want)
		}
		if again := reflect.FuncOf(test.in, test.out, test.variadic); again != got {
			t.Errorf("second FuncOf(%v, %v, %v) = %v, want identical %v", test.in, test.out, test.variadic, again, got)
		}
		if got.Comparable() {
			t.Errorf("FuncOf(%v, %v, %v) is comparable", test.in, test.out, test.variadic)
		}
	}
}

func TestFuncOfDynamicType(t *testing.T) {
	parameterType := reflect.PointerTo(reflect.TypeFor[funcOfNamed]())
	got := reflect.FuncOf(
		[]reflect.Type{parameterType, reflect.TypeFor[[]string]()},
		[]reflect.Type{reflect.TypeFor[bool]()},
		true,
	)
	if got.String() != "func(*reflect_test.funcOfNamed, ...string) bool" {
		t.Fatalf("FuncOf returned %v", got)
	}
	if got.In(0) != parameterType || got.In(1) != reflect.TypeFor[[]string]() || got.Out(0) != reflect.TypeFor[bool]() {
		t.Fatalf("FuncOf returned incorrect parameter or result types")
	}
	if !got.IsVariadic() {
		t.Fatal("FuncOf returned a non-variadic type")
	}
	if reflect.PointerTo(got).Elem() != got {
		t.Fatal("PointerTo(FuncOf(...)).Elem() did not preserve type identity")
	}

	in := make([]reflect.Type, 51)
	for i := range in {
		in[i] = reflect.TypeFor[int]()
	}
	if got := reflect.FuncOf(in, nil, false); got.NumIn() != len(in) {
		t.Fatalf("FuncOf with 51 inputs has %d inputs", got.NumIn())
	}
}

func TestFuncOfResultCount(t *testing.T) {
	result := reflect.TypeFor[funcOfNamed]()
	out := make([]reflect.Type, 128)
	for i := range out {
		out[i] = result
	}
	for _, test := range []struct {
		in       []reflect.Type
		out      []reflect.Type
		variadic bool
	}{
		{out: out},
		{in: []reflect.Type{reflect.TypeFor[[]int]()}, out: out[:127], variadic: true},
	} {
		typ := reflect.FuncOf(test.in, test.out, test.variadic)
		if typ.NumIn() != len(test.in) || typ.NumOut() != len(test.out) || typ.IsVariadic() != test.variadic {
			t.Fatalf("FuncOf has %d inputs, %d outputs, variadic %v", typ.NumIn(), typ.NumOut(), typ.IsVariadic())
		}
		for i := range test.out {
			if got := typ.Out(i); got != result {
				t.Fatalf("Out(%d) = %v, want %v", i, got, result)
			}
		}
		if again := reflect.FuncOf(test.in, test.out, test.variadic); again != typ {
			t.Fatal("FuncOf did not preserve type identity")
		}
		if reflect.PointerTo(typ).Elem() != typ {
			t.Fatal("PointerTo(FuncOf(...)) lost the function type")
		}
	}
}

func TestFuncOfPanics(t *testing.T) {
	assertPanic := func(name string, fn func()) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Errorf("%s did not panic", name)
			}
		}()
		fn()
	}

	assertPanic("variadic without inputs", func() {
		reflect.FuncOf(nil, nil, true)
	})
	assertPanic("variadic with non-slice input", func() {
		reflect.FuncOf([]reflect.Type{reflect.TypeFor[int]()}, nil, true)
	})

	in := make([]reflect.Type, 129)
	for i := range in {
		in[i] = reflect.TypeFor[int]()
	}
	assertPanic("too many arguments", func() {
		reflect.FuncOf(in, nil, false)
	})

	out := make([]reflect.Type, 129)
	for i := range out {
		out[i] = reflect.TypeFor[int]()
	}
	assertPanic("too many results", func() {
		reflect.FuncOf(nil, out, false)
	})
}

func TestStructOfRuntimeConstruction(t *testing.T) {
	uint64Type := reflect.TypeFor[uint64]()
	if got, want := reflect.StructOf([]reflect.StructField{{Name: "Y", Type: uint64Type}}), reflect.TypeFor[struct{ Y uint64 }](); got != want {
		t.Fatalf("StructOf({Y uint64}) = %v, want existing type %v", got, want)
	}
	if got, want := reflect.StructOf(nil), reflect.TypeFor[struct{}](); got != want {
		t.Fatalf("StructOf(nil) = %v, want existing type %v", got, want)
	}

	pointerType := reflect.TypeFor[*int]()
	arrayType := reflect.ArrayOf(2, pointerType)
	fields := []reflect.StructField{
		{Name: "Byte", Type: reflect.TypeFor[byte]()},
		{Name: "Pointer", Type: pointerType},
		{Name: "Pointers", Type: arrayType, Tag: `json:"pointers"`},
	}
	structType := reflect.StructOf(fields)
	if got, want := structType.String(), `struct { Byte uint8; Pointer *int; Pointers [2]*int "json:\"pointers\"" }`; got != want {
		t.Fatalf("StructOf(fields).String() = %q, want %q", got, want)
	}
	if got := reflect.StructOf(fields); got != structType {
		t.Fatalf("second StructOf(fields) = %v, want %v", got, structType)
	}
	if got := reflect.PointerTo(structType).Elem(); got != structType {
		t.Fatalf("PointerTo(StructOf(fields)).Elem() = %v, want %v", got, structType)
	}
	if !structType.Comparable() {
		t.Fatal("StructOf(fields).Comparable() = false, want true")
	}

	type layout struct {
		A byte
		B *int
		C [2]*int
	}
	if got, want := structType.Size(), unsafe.Sizeof(layout{}); got != want {
		t.Fatalf("StructOf(fields).Size() = %d, want %d", got, want)
	}
	if got, want := structType.Align(), int(unsafe.Alignof(layout{})); got != want {
		t.Fatalf("StructOf(fields).Align() = %d, want %d", got, want)
	}
	wantOffsets := []uintptr{
		unsafe.Offsetof(layout{}.A),
		unsafe.Offsetof(layout{}.B),
		unsafe.Offsetof(layout{}.C),
	}
	for i, want := range wantOffsets {
		if got := structType.Field(i).Offset; got != want {
			t.Errorf("StructOf(fields).Field(%d).Offset = %d, want %d", i, got, want)
		}
	}
	if got := structType.Field(2).Tag.Get("json"); got != "pointers" {
		t.Fatalf("StructOf(fields).Field(2).Tag.Get(\"json\") = %q, want %q", got, "pointers")
	}

	type trailingZeroLayout struct {
		A byte
		B [0]uint64
	}
	trailingZeroType := reflect.StructOf([]reflect.StructField{
		{Name: "Byte", Type: reflect.TypeFor[byte]()},
		{Name: "Zero", Type: reflect.TypeFor[[0]uint64]()},
	})
	if got, want := trailingZeroType.Size(), unsafe.Sizeof(trailingZeroLayout{}); got != want {
		t.Fatalf("StructOf with trailing zero-sized field has size %d, want %d", got, want)
	}

	first := 41
	second := 42
	value := reflect.New(structType).Elem()
	value.Field(1).Set(reflect.ValueOf(&first))
	value.Field(2).Index(1).Set(reflect.ValueOf(&second))
	checkConstructedType[struct {
		Byte     byte
		Pointer  *int
		Pointers [2]*int `json:"pointers"`
	}](t, value)
	runtime.GC()
	if got := value.Field(1).Elem().Int(); got != int64(first) {
		t.Fatalf("first pointer field after GC = %d, want %d", got, first)
	}
	if got := value.Field(2).Index(1).Elem().Int(); got != int64(second) {
		t.Fatalf("array pointer field after GC = %d, want %d", got, second)
	}
	iface := value.Interface()
	runtime.GC()
	if got := reflect.ValueOf(iface).Field(1).Elem().Int(); got != int64(first) {
		t.Fatalf("interface struct pointer field after GC = %d, want %d", got, first)
	}
	if iface != value.Interface() {
		t.Fatal("dynamic struct value is not equal to itself")
	}

	structMap := reflect.MakeMap(reflect.MapOf(structType, reflect.TypeFor[int]()))
	structMap.SetMapIndex(value, reflect.ValueOf(7))
	if got := structMap.MapIndex(value).Int(); got != 7 {
		t.Fatalf("map value with dynamic struct key = %d, want 7", got)
	}

	embeddedType := reflect.StructOf([]reflect.StructField{{
		Name:      "StructOfEmbedded",
		Type:      reflect.TypeFor[StructOfEmbedded](),
		Anonymous: true,
	}})
	if got, want := embeddedType.String(), "struct { reflect_test.StructOfEmbedded }"; got != want {
		t.Fatalf("embedded StructOf.String() = %q, want %q", got, want)
	}
	embedded := reflect.New(embeddedType).Elem()
	embedded.FieldByName("Value").SetInt(9)
	if got := embedded.Field(0).Field(0).Int(); got != 9 {
		t.Fatalf("promoted embedded field = %d, want 9", got)
	}

	unexportedType := reflect.StructOf([]reflect.StructField{{
		Name:    "value",
		PkgPath: "reflect_test",
		Type:    reflect.TypeFor[int](),
	}})
	if got := unexportedType.Field(0).PkgPath; got != "reflect_test" {
		t.Fatalf("unexported field PkgPath = %q, want %q", got, "reflect_test")
	}

	if reflect.StructOf([]reflect.StructField{{
		Name: "Values",
		Type: reflect.TypeFor[[]int](),
	}}).Comparable() {
		t.Fatal("StructOf with slice field is comparable")
	}

	checkPanic := func(name string, fn func()) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Errorf("%s did not panic", name)
			}
		}()
		fn()
	}
	checkPanic("missing field name", func() {
		reflect.StructOf([]reflect.StructField{{Type: uint64Type}})
	})
	checkPanic("invalid field name", func() {
		reflect.StructOf([]reflect.StructField{{Name: "1field", Type: uint64Type}})
	})
	checkPanic("missing field type", func() {
		reflect.StructOf([]reflect.StructField{{Name: "Field"}})
	})
	checkPanic("duplicate field name", func() {
		reflect.StructOf([]reflect.StructField{
			{Name: "Field", Type: uint64Type},
			{Name: "Field", Type: uint64Type},
		})
	})
	checkPanic("different package paths", func() {
		reflect.StructOf([]reflect.StructField{
			{Name: "first", PkgPath: "one", Type: uint64Type},
			{Name: "second", PkgPath: "two", Type: uint64Type},
		})
	})
	methodType := reflect.StructOf([]reflect.StructField{{
		Name:      "StructOfEmbeddedWithMethod",
		Type:      reflect.TypeFor[StructOfEmbeddedWithMethod](),
		Anonymous: true,
	}})
	if methodType.NumMethod() != 1 {
		t.Fatalf("StructOf embedded method count = %d, want 1", methodType.NumMethod())
	}
	method, ok := methodType.MethodByName("Method")
	if !ok {
		t.Fatal("StructOf promoted method was not found")
	}
	methodValue := reflect.New(methodType).Elem()
	if got := method.Func.Call([]reflect.Value{methodValue})[0].Int(); got != 42 {
		t.Fatalf("StructOf Method.Func returned %d, want 42", got)
	}
	if got := methodValue.MethodByName("Method").Call(nil)[0].Int(); got != 42 {
		t.Fatalf("StructOf method value returned %d, want 42", got)
	}
	interfaceType := reflect.TypeFor[structOfMethod]()
	if !methodType.Implements(interfaceType) {
		t.Fatal("StructOf type does not implement structOfMethod")
	}
	for i, value := range []structOfMethod{
		structOfStaticMethod[int]{0},
		structOfStaticMethod[string]{1},
		structOfStaticMethod[bool]{2},
		structOfStaticMethod[byte]{3},
		structOfStaticMethod[float64]{4},
	} {
		if got := callStructOfMethod(value); got != i {
			t.Fatalf("static interface method %d returned %d", i, got)
		}
	}
	if got := callStructOfMethod(methodValue.Interface().(structOfMethod)); got != 42 {
		t.Fatalf("StructOf interface method returned %d, want 42", got)
	}
	t.Run("nil interface", func(t *testing.T) {
		defer func() {
			if recovered := recover(); recovered == nil {
				t.Error("nil interface call did not panic")
			} else if _, ok := recovered.(runtime.Error); !ok {
				t.Errorf("nil interface call panicked with %T, want runtime.Error", recovered)
			}
		}()
		callStructOfMethod(nil)
	})

	pointerMethodType := reflect.StructOf([]reflect.StructField{{
		Name:      "StructOfEmbeddedPointer",
		Type:      reflect.TypeFor[*StructOfEmbeddedPointer](),
		Anonymous: true,
	}})
	pointerMethodValue := reflect.New(pointerMethodType).Elem()
	pointerMethodValue.Field(0).Set(reflect.ValueOf(&StructOfEmbeddedPointer{Value: 42}))
	if got := pointerMethodValue.Interface().(structOfMethod).Method(); got != 42 {
		t.Fatalf("StructOf pointer interface method returned %d, want 42", got)
	}
	pointerMethodValue.Interface().(structOfSetter).Set(43)
	if got := pointerMethodValue.Field(0).Elem().Field(0).Int(); got != 43 {
		t.Fatalf("StructOf pointer interface Set stored %d, want 43", got)
	}
	dynamicPointerType := reflect.PointerTo(pointerMethodType)
	if dynamicPointerType.NumMethod() != 2 {
		t.Fatalf("PointerTo(StructOf) method count = %d, want 2", dynamicPointerType.NumMethod())
	}
	if got := pointerMethodValue.Addr().Interface().(structOfMethod).Method(); got != 43 {
		t.Fatalf("PointerTo(StructOf) interface method returned %d, want 43", got)
	}
	interfaceMethodType := reflect.StructOf([]reflect.StructField{{
		Name:      "StructOfEmbeddedInterface",
		Type:      reflect.TypeFor[StructOfEmbeddedInterface](),
		Anonymous: true,
	}})
	if !interfaceMethodType.Implements(interfaceType) {
		t.Fatal("StructOf embedded interface type does not implement structOfMethod")
	}
	interfaceMethodValue := reflect.New(interfaceMethodType).Elem()
	interfaceMethodValue.Field(0).Set(reflect.ValueOf(StructOfEmbeddedWithMethod{}))
	checkPanic("embedded interface method call", func() {
		interfaceMethodValue.Interface().(structOfMethod).Method()
	})
	bothType := reflect.StructOf([]reflect.StructField{
		{Name: "StructOfEmbeddedSetter", Type: reflect.TypeFor[StructOfEmbeddedSetter](), Anonymous: true},
		{Name: "StructOfEmbeddedInterface", Type: reflect.TypeFor[StructOfEmbeddedInterface](), Anonymous: true},
	})
	type bothMethods interface {
		structOfMethod
		structOfSetter
	}
	if !bothType.Implements(reflect.TypeFor[bothMethods]()) {
		t.Fatal("StructOf with two interfaces does not implement bothMethods")
	}
	abiType := reflect.StructOf([]reflect.StructField{{
		Name:      "StructOfEmbeddedABI",
		Type:      reflect.TypeFor[StructOfEmbeddedABI](),
		Anonymous: true,
	}})
	abiValue := reflect.New(abiType).Elem()
	abiValue.Field(0).Field(0).SetInt(40)
	abi := abiValue.Interface().(structOfABI)
	a, b, pair, text := abi.Mix(1, 2, StructOfPair{3, 4}, "five")
	if a != 1 || b != 42 || pair != (StructOfPair{3, 4}) || text != "five" {
		t.Fatalf("StructOf mixed ABI method returned %d, %d, %v, %q", a, b, pair, text)
	}
	if got := abi.Sum(1, 2); got != 43 {
		t.Fatalf("StructOf variadic interface method returned %d, want 43", got)
	}
	sum := abiValue.MethodByName("Sum")
	if got := sum.CallSlice([]reflect.Value{reflect.ValueOf([]int{1, 2})})[0].Int(); got != 43 {
		t.Fatalf("StructOf variadic method value returned %d, want 43", got)
	}
	withExtra := reflect.StructOf([]reflect.StructField{
		{Name: "StructOfEmbeddedWithMethod", Type: reflect.TypeFor[StructOfEmbeddedWithMethod](), Anonymous: true},
		{Name: "Value", Type: uint64Type},
	})
	if got := reflect.New(withExtra).Elem().Interface().(structOfMethod).Method(); got != 42 {
		t.Fatalf("StructOf with a small embedded receiver returned %d, want 42", got)
	}
	type prefixMethods interface {
		A() int
		A0() int
	}
	prefixType := reflect.StructOf([]reflect.StructField{{
		Name: "Prefix", Type: reflect.TypeFor[prefixMethods](), Anonymous: true,
	}})
	if !prefixType.Implements(reflect.TypeFor[prefixMethods]()) || !reflect.PointerTo(prefixType).Implements(reflect.TypeFor[prefixMethods]()) {
		t.Fatal("StructOf with prefix-ordered methods does not implement prefixMethods")
	}
	if prefixType.Method(0).Name != "A" || prefixType.Method(1).Name != "A0" {
		t.Fatalf("StructOf method order = %q, %q; want A, A0", prefixType.Method(0).Name, prefixType.Method(1).Name)
	}
	checkPanic("map with uncomparable struct key", func() {
		reflect.MapOf(reflect.StructOf([]reflect.StructField{{
			Name: "Values",
			Type: reflect.TypeFor[[]int](),
		}}), uint64Type)
	})
}

func TestStructOfConcurrentConstruction(t *testing.T) {
	fields := []reflect.StructField{{
		Name:      "StructOfEmbeddedWithMethod",
		Type:      reflect.TypeFor[StructOfEmbeddedWithMethod](),
		Tag:       "concurrent",
		Anonymous: true,
	}}
	const count = 8
	type result struct {
		structType  reflect.Type
		pointerType reflect.Type
		methodType  reflect.Type
	}
	results := make(chan result, count)
	for range count {
		go func() {
			typ := reflect.StructOf(fields)
			pointer := reflect.PointerTo(typ)
			results <- result{typ, pointer, pointer.Method(0).Type}
		}()
	}

	want := <-results
	for range count - 1 {
		if got := <-results; got != want {
			t.Fatalf("concurrent StructOf returned different type identities: %v and %v", got, want)
		}
	}
	if got := want.methodType.In(0); got != want.pointerType {
		t.Fatalf("method receiver = %v, want %v", got, want.pointerType)
	}
}

func TestCanSeqFunction(t *testing.T) {
	type namedBool bool

	tests := []struct {
		name     string
		typ      reflect.Type
		wantSeq  bool
		wantSeq2 bool
	}{
		{"seq", reflect.TypeFor[func(func(int) bool)](), true, false},
		{"seq2", reflect.TypeFor[func(func(int, string) bool)](), false, true},
		{"no result", reflect.TypeFor[func(func(int))](), false, false},
		{"named bool", reflect.TypeFor[func(func(int) namedBool)](), false, false},
		{"outer result", reflect.TypeFor[func(func(int) bool) bool](), false, false},
		{"two inputs", reflect.TypeFor[func(func(int) bool, int)](), false, false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := test.typ.CanSeq(); got != test.wantSeq {
				t.Errorf("CanSeq() = %v, want %v", got, test.wantSeq)
			}
			if got := test.typ.CanSeq2(); got != test.wantSeq2 {
				t.Errorf("CanSeq2() = %v, want %v", got, test.wantSeq2)
			}
		})
	}
}

// TinyGo stores pointer-to-pointer types as tagged pointers.
func TestPointerToPointerComparable(t *testing.T) {
	var p *int
	pp := &p
	for _, typ := range []reflect.Type{reflect.TypeOf(pp), reflect.TypeOf(&pp)} {
		if !typ.Comparable() {
			t.Errorf("TypeOf(%v).Comparable() = false, want true", typ)
		}
	}
}

func TestStructTagHexEscapes(t *testing.T) {
	typ := reflect.TypeOf(struct {
		A int "\x1d\x1e\x1f\ufdef\U000e000f"
	}{})
	want := `struct { A int "\x1d\x1e\x1f\ufdef\U000e000f" }`
	if got := typ.String(); got != want {
		t.Errorf("String() = %s, want %s", got, want)
	}
}
