package lib

import "reflect"

type Checker = func(any) bool

func GenericFunction[T any]() any {
	type Local struct{ Value T }
	return func(value Local) T { return value.Value }
}

func GenericWithLocals[T any]() (any, any, Checker, Checker) {
	type UsesT struct{ V T }
	type NoT struct{ V int }
	var z T
	return UsesT{V: z}, NoT{V: 42},
		func(x any) bool { _, ok := x.(UsesT); return ok },
		func(x any) bool { _, ok := x.(NoT); return ok }
}

func SiblingClosures() (any, any, Checker, Checker) {
	var av, bv any
	var ac, bc Checker
	func() {
		type Foo struct{ V int }
		av = Foo{V: 1}
		ac = func(x any) bool { _, ok := x.(Foo); return ok }
	}()
	func() {
		type Foo struct{ V int }
		bv = Foo{V: 2}
		bc = func(x any) bool { _, ok := x.(Foo); return ok }
	}()
	return av, bv, ac, bc
}

// Generic has a method that declares a local type.
type Generic[T any] struct{}

func (Generic[T]) Local() any {
	type Local struct{ V T }
	return Local{}
}

func (Generic[T]) ClosureLocal() any {
	return func() any {
		type Local struct{ V T }
		return Local{}
	}()
}

func (Generic[T]) TypeArgLocal() reflect.Type {
	type Local struct{ V T }
	return reflect.TypeFor[Local]()
}

// Any is before PassedLocal in name order.
func Any[T any](v T) any { return v }

func PassedLocal[T any](v T) any {
	type Local struct{ V T }
	return Any(Local{v})
}
