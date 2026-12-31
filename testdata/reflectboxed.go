package main

// Most types below are put in an interface only through reflect. The program
// itself puts methodBoxT, cloneT and myErr in an interface.

import (
	"errors"
	"maps"
	"reflect"
	"unsafe"
)

type stringer interface{ String() string }

type fieldT struct{ v int }

func (fieldT) String() string { return "field" }

type elemT struct{ v int }

func (elemT) String() string { return "slice elem" }

type arrT struct{ v int }

func (arrT) String() string { return "array elem" }

type keyT struct{ v int }

func (keyT) String() string { return "map key" }

type valT struct{ v int }

func (valT) String() string { return "map value" }

type mapKeysT struct{ v int }

func (mapKeysT) String() string { return "MapKeys key" }

type chanT struct{ v int }

func (chanT) String() string { return "chan elem" }

type ptrT struct{ v int }

func (ptrT) String() string { return "pointer elem" }

type addrT struct{ v int }

func (*addrT) String() string { return "addr of slice elem" }

type resultT struct{ v int }

func (resultT) String() string { return "call result" }

type deepT struct{ v int }

func (deepT) String() string { return "nested field" }

type cloneT struct{ v int }

func (cloneT) String() string { return "maps.Clone value" }

type seqT struct{ v int }

func (seqT) String() string { return "Seq value" }

type sliceAtT struct{ v int }

func (sliceAtT) String() string { return "SliceAt elem" }

type convT int

func (convT) String() string { return "Convert via MethodByName" }

type paramT struct{ v int }

func (paramT) String() string { return "New from interface method param" }

type setter interface{ Set(paramT) }

type methodBoxT struct{ v int }

func (methodBoxT) String() string { return "boxed in method called by reflect" }

type caller struct{}

//go:noinline
func (caller) Box() {
	sink = methodBoxT{}
}

var sink any

type myErr struct{ s string }

func (e *myErr) Error() string  { return e.s }
func (e *myErr) String() string { return "errors.As target" }

type outer struct {
	F    fieldT
	S    []elemT
	A    [1]arrT
	M    map[keyT]valT
	C    chan chanT
	P    *ptrT
	Addr []addrT
	Fn   func() resultT
	In   struct{ D struct{ X deepT } }
	K    map[mapKeysT]int
	It   func(yield func(seqT) bool)
}

func show(v reflect.Value) {
	if s, ok := v.Interface().(stringer); ok {
		println("ok  ", s.String())
	} else {
		println("FAIL", v.Type().String())
	}
}

func showAny(x any) {
	if s, ok := x.(stringer); ok {
		println("ok  ", s.String())
	} else {
		println("FAIL")
	}
}

//go:noinline
func mk() any {
	c := make(chan chanT, 1)
	c <- chanT{}
	return outer{
		S: []elemT{{}}, M: map[keyT]valT{{}: {}}, C: c, P: &ptrT{},
		Addr: []addrT{{}}, Fn: func() resultT { return resultT{} },
		K:  map[mapKeysT]int{{}: 1},
		It: func(yield func(seqT) bool) { yield(seqT{}) },
	}
}

//go:noinline
func funcParam(f any) reflect.Type {
	return reflect.TypeOf(f).In(0)
}

var backing [1]int

func main() {
	v := reflect.ValueOf(mk())
	show(v.Field(0))
	show(v.Field(1).Index(0))
	show(v.Field(2).Index(0))
	it := v.Field(3).MapRange()
	for it.Next() {
		show(it.Key())
		show(it.Value())
	}
	r, _ := v.Field(4).Recv()
	show(r)
	show(v.Field(5).Elem())
	show(v.Field(6).Index(0).Addr())
	show(v.Field(7).Call(nil)[0])
	show(v.Field(8).Field(0).Field(0))
	for _, k := range v.Field(9).MapKeys() {
		show(k)
	}
	for x := range v.Field(10).Seq() {
		show(x)
	}

	s := reflect.SliceAt(funcParam(func(sliceAtT) {}), unsafe.Pointer(&backing), 1)
	show(s.Index(0))

	rv := reflect.ValueOf(reflect.ValueOf(1))
	out := rv.MethodByName("Convert").Call([]reflect.Value{reflect.ValueOf(funcParam(func(convT) {}))})[0]
	show(out.Interface().(reflect.Value))

	param := reflect.TypeOf((*setter)(nil)).Elem().Method(0).Type.In(0)
	show(reflect.New(param).Elem())

	reflect.ValueOf(caller{}).Method(0).Call(nil)
	showAny(sink)

	m := maps.Clone(map[int]cloneT{1: {}})
	showAny(m[1])

	var err error = &myErr{"x"}
	var target interface {
		error
		String() string
	}
	if errors.As(err, &target) {
		println("ok  ", target.String())
	} else {
		println("FAIL errors.As")
	}
}
