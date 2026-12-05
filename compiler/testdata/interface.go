// This file tests interface types and interface builtins.

package main

import "unsafe"

// Test interface construction.

func simpleType() interface{} {
	return 0
}

func pointerType() interface{} {
	// Pointers have an element type, in this case int.
	var v *int
	return v
}

func interfaceType() interface{} {
	// Interfaces can exist in interfaces, but only indirectly (through
	// pointers).
	var v *error
	return v
}

func anonymousInterfaceType() interface{} {
	var v *interface {
		String() string
	}
	return v
}

// Test interface builtins.

func isInt(itf interface{}) bool {
	_, ok := itf.(int)
	return ok
}

type assertionElem uint32

func assertionOnlyTypes(itf interface{}) bool {
	switch itf.(type) {
	case []assertionElem, [3]assertionElem, *[3]assertionElem,
		map[assertionElem]assertionElem, chan assertionElem, struct{ Value assertionElem }:
		return true
	default:
		return false
	}
}

func isError(itf interface{}) bool {
	// Interface assert on (builtin) named interface type.
	_, ok := itf.(error)
	return ok
}

func isStringer(itf interface{}) bool {
	// Interface assert on anonymous interface type.
	_, ok := itf.(interface {
		String() string
	})
	return ok
}

type fooInterface interface {
	String() string
	foo(int) byte
}

func callFooMethod(itf fooInterface) uint8 {
	return itf.foo(3)
}

func callErrorMethod(itf error) string {
	return itf.Error()
}

//go:linkname decomposeInterface runtime.decomposeInterface
func decomposeInterface(itf interface{}) (unsafe.Pointer, unsafe.Pointer)

// The compiler lowers this call inline to the two words of the interface.
func interfaceWords(itf interface{}) (unsafe.Pointer, unsafe.Pointer) {
	return decomposeInterface(itf)
}

func equal(x, y any) bool {
	return x == y
}
