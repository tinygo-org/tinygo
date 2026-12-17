package runtime

// This file implements Go interfaces.
//
// Interfaces are represented as a pair of {typecode, value}, where value can be
// anything (including non-pointers).

import (
	"unsafe"

	_ "internal/reflectlite"
)

type _interface struct {
	typecode unsafe.Pointer
	value    unsafe.Pointer
}

func composeInterface(typecode, value unsafe.Pointer) _interface {
	return _interface{typecode, value}
}

// The compiler lowers each call inline to the two words of the interface.
func decomposeInterface(i _interface) (unsafe.Pointer, unsafe.Pointer)

//go:linkname composeAny runtime.composeInterface
func composeAny(typecode, value unsafe.Pointer) any

// decomposeAny splits an interface value into its type code and value word.
//
// The usual way to do this inside the runtime is
// *(*_interface)(unsafe.Pointer(&i)), but that takes the address of a local,
// which escapes and therefore allocates at -opt=0. Reach decomposeInterface by
// linkname instead. The compiler lowers the call inline, so it takes no address
// and does not allocate.
//
//go:linkname decomposeAny runtime.decomposeInterface
func decomposeAny(i any) (typecode, value unsafe.Pointer)

// Return true iff both interfaces are equal.
// This is implemented by reflectlite.
func interfaceEqual(x, y any) bool

func panicUncomparable() {
	runtimePanic(errUncomparable)
}

// interfaceTypeAssert is called when a type assert without comma-ok still
// returns false.
func interfaceTypeAssert(ok bool) {
	if !ok {
		runtimePanic(errTypeAssert)
	}
}

// Implemented in the internal/reflectlite package.
func typeImplementsMethodSet(actualTypeNum, assertedMethodSet unsafe.Pointer) bool

// The following declarations are only used during IR construction. They are
// lowered to inline IR in the interface lowering pass.
// See compiler/interface-lowering.go for details.

type structField struct {
	typecode unsafe.Pointer // type of this struct field
	data     *uint8         // pointer to byte array containing name, tag, varint-encoded offset, and some flags
}

// Pseudo function call used during a type assert. It is used during interface
// lowering, to assign the lowest type numbers to the types with the most type
// asserts. Also, it is replaced with const false if this type assert can never
// happen.
func typeAssert(actualType unsafe.Pointer, assertedType *uint8) bool
