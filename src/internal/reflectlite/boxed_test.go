//go:build !tinygo.wasm

package reflectlite_test

import (
	"errors"
	"maps"
	"reflect"
	"testing"
	"unsafe"
)

// Most types below are put in an interface only through reflect. A call to
// reflect.StructOf in this package boxes all types and hides a failure.

type boxedStringer interface{ String() string }

type boxedField struct{ v int }

func (boxedField) String() string { return "field" }

type boxedElem struct{ v int }

func (boxedElem) String() string { return "slice elem" }

type boxedArr struct{ v int }

func (boxedArr) String() string { return "array elem" }

type boxedKey struct{ v int }

func (boxedKey) String() string { return "map key" }

type boxedVal struct{ v int }

func (boxedVal) String() string { return "map value" }

type boxedMapKeys struct{ v int }

func (boxedMapKeys) String() string { return "MapKeys key" }

type boxedChan struct{ v int }

func (boxedChan) String() string { return "chan elem" }

type boxedPtr struct{ v int }

func (boxedPtr) String() string { return "pointer elem" }

type boxedAddr struct{ v int }

func (*boxedAddr) String() string { return "addr of slice elem" }

type boxedResult struct{ v int }

func (boxedResult) String() string { return "call result" }

type boxedDeep struct{ v int }

func (boxedDeep) String() string { return "nested field" }

type boxedClone struct{ v int }

func (boxedClone) String() string { return "maps.Clone value" }

type boxedSeq struct{ v int }

func (boxedSeq) String() string { return "Seq value" }

type boxedSliceAt struct{ v int }

func (boxedSliceAt) String() string { return "SliceAt elem" }

type boxedConv int

func (boxedConv) String() string { return "Convert via MethodByName" }

type boxedParam struct{ v int }

func (boxedParam) String() string { return "New from interface method param" }

type boxedSetter interface{ Set(boxedParam) }

type boxedMethodBox struct{ v int }

func (boxedMethodBox) String() string { return "boxed in method called by reflect" }

type boxedCaller struct{}

//go:noinline
func (boxedCaller) Box() {
	boxedSink = boxedMethodBox{}
}

var boxedSink any

type boxedMyErr struct{ s string }

func (e *boxedMyErr) Error() string  { return e.s }
func (e *boxedMyErr) String() string { return "errors.As target" }

var boxedTarget interface {
	error
	String() string
}

type boxedOuter struct {
	F    boxedField
	S    []boxedElem
	A    [1]boxedArr
	M    map[boxedKey]boxedVal
	C    chan boxedChan
	P    *boxedPtr
	Addr []boxedAddr
	Fn   func() boxedResult
	In   struct{ D struct{ X boxedDeep } }
	K    map[boxedMapKeys]int
	It   func(yield func(boxedSeq) bool)
}

var boxedBacking [1]int

//go:noinline
func makeBoxedOuter() any {
	c := make(chan boxedChan, 1)
	c <- boxedChan{}
	return boxedOuter{
		S: []boxedElem{{}}, M: map[boxedKey]boxedVal{{}: {}}, C: c, P: &boxedPtr{},
		Addr: []boxedAddr{{}}, Fn: func() boxedResult { return boxedResult{} },
		K:  map[boxedMapKeys]int{{}: 1},
		It: func(yield func(boxedSeq) bool) { yield(boxedSeq{}) },
	}
}

//go:noinline
func boxedFuncParam(f any) reflect.Type {
	return reflect.TypeOf(f).In(0)
}

func checkBoxed(t *testing.T, x any, want string) {
	t.Helper()
	if s, ok := x.(boxedStringer); !ok {
		t.Errorf("%s: type assert failed", want)
	} else if got := s.String(); got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}

func TestBoxedByReflect(t *testing.T) {
	check := func(v reflect.Value, want string) {
		t.Helper()
		checkBoxed(t, v.Interface(), want)
	}
	v := reflect.ValueOf(makeBoxedOuter())
	check(v.Field(0), "field")
	check(v.Field(1).Index(0), "slice elem")
	check(v.Field(2).Index(0), "array elem")
	for it := v.Field(3).MapRange(); it.Next(); {
		check(it.Key(), "map key")
		check(it.Value(), "map value")
	}
	r, _ := v.Field(4).Recv()
	check(r, "chan elem")
	check(v.Field(5).Elem(), "pointer elem")
	check(v.Field(6).Index(0).Addr(), "addr of slice elem")
	check(v.Field(7).Call(nil)[0], "call result")
	check(v.Field(8).Field(0).Field(0), "nested field")
	check(v.Field(9).MapKeys()[0], "MapKeys key")
	for x := range v.Field(10).Seq() {
		check(x, "Seq value")
	}

	s := reflect.SliceAt(boxedFuncParam(func(boxedSliceAt) {}), unsafe.Pointer(&boxedBacking), 1)
	check(s.Index(0), "SliceAt elem")

	conv := reflect.ValueOf(boxedFuncParam(func(boxedConv) {}))
	out := reflect.ValueOf(reflect.ValueOf(1)).MethodByName("Convert").Call([]reflect.Value{conv})[0]
	check(out.Interface().(reflect.Value), "Convert via MethodByName")

	param := reflect.TypeFor[boxedSetter]().Method(0).Type.In(0)
	check(reflect.New(param).Elem(), "New from interface method param")
}

func TestBoxedInCalledMethod(t *testing.T) {
	reflect.ValueOf(boxedCaller{}).Method(0).Call(nil)
	checkBoxed(t, boxedSink, "boxed in method called by reflect")

	m := maps.Clone(map[int]boxedClone{1: {}})
	checkBoxed(t, m[1], "maps.Clone value")

	var err error = &boxedMyErr{"x"}
	if !errors.As(err, &boxedTarget) {
		t.Error("errors.As failed")
	} else if got := boxedTarget.String(); got != "errors.As target" {
		t.Errorf("String() = %q, want %q", got, "errors.As target")
	}
}
