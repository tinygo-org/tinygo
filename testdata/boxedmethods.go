package main

// Each type below is put in an interface only inside a method. The program
// does not use reflect.

import "maps"

type namer interface{ Name() string }
type boxer interface{ Box() any }

type viaInterface struct{}

func (viaInterface) Name() string { return "method called through an interface" }

type viaMethodValue struct{}

func (viaMethodValue) Name() string { return "method value" }

type viaPromoted struct{}

func (viaPromoted) Name() string { return "promoted method" }

type viaGoroutine struct{}

func (viaGoroutine) Name() string { return "method expression in a goroutine" }

type viaTypeAssert struct{}

func (viaTypeAssert) Name() string { return "interface from a type assert" }

type viaDefer struct{}

func (viaDefer) Name() string { return "deferred method value" }

type viaGeneric[T any] struct{ v T }

func (viaGeneric[T]) Name() string { return "generic type" }

type viaGlobal struct{}

func (*viaGlobal) Name() string { return "global interface" }

type viaClone struct{}

func (viaClone) Name() string { return "maps.Clone interface value" }

type boxA struct{}

func (boxA) Box() any { return viaInterface{} }

type boxB struct{}

func (boxB) Box() any { return viaMethodValue{} }

type inner struct{}

func (inner) Box() any { return viaPromoted{} }

type outer struct{ inner }

type boxD struct{}

func (boxD) Box() any { return viaGoroutine{} }

type boxE struct{}

func (boxE) Box() any { return viaTypeAssert{} }

type boxF struct{}

func (boxF) Box() any {
	sink = viaDefer{}
	return nil
}

type boxG struct{}

func (*boxG) Box() any { return viaGeneric[int]{} }

type boxClone struct{}

func (boxClone) Box() any { return viaClone{} }

var global any = &viaGlobal{}

var sink any

//go:noinline
func check(x any) {
	if n, ok := x.(namer); ok {
		println("ok  ", n.Name())
	} else {
		println("FAIL")
	}
}

func main() {
	var b boxer = boxA{}
	check(b.Box())

	f := boxB{}.Box
	check(f())

	b = outer{}
	check(b.Box())

	done := make(chan any)
	go func() { done <- boxD.Box(boxD{}) }()
	check(<-done)

	var x any = boxE{}
	if bb, ok := x.(boxer); ok {
		check(bb.Box())
	}

	func() {
		defer boxF{}.Box()
	}()
	check(sink)

	b = &boxG{}
	check(b.Box())

	check(global)

	m := maps.Clone(map[any]any{1: boxClone{}})
	check(m[1].(boxer).Box())
}
