package reflectlite

import (
	"internal/abi"
	"internal/gclayout"
	"internal/itoa"
	"math"
	"tinygo"
	"unsafe"
)

type valueFlags uint8

// Flags list some useful flags that contain some extra information not
// contained in an interface{} directly, like whether this value was exported at
// all (it is possible to read unexported fields using reflection, but it is not
// possible to modify them).
const (
	valueFlagIndirect valueFlags = 1 << iota
	valueFlagExported
	valueFlagEmbedRO
	valueFlagStickyRO

	valueFlagRO = valueFlagEmbedRO | valueFlagStickyRO
)

func (v valueFlags) ro() valueFlags {
	if v&valueFlagRO != 0 {
		return valueFlagStickyRO
	}
	return 0
}

type Value struct {
	typecode *RawType
	value    unsafe.Pointer
	flags    valueFlags
}

// isIndirect returns whether the value pointer in this Value is always a
// pointer to the value. If it is false, it is only a pointer to the value if
// the value is bigger than a pointer.
func (v Value) isIndirect() bool {
	return v.flags&valueFlagIndirect != 0
}

// isExported returns whether the value represented by this Value could be
// accessed without violating type system constraints. For example, it is not
// set for unexported struct fields.
func (v Value) isExported() bool {
	return v.flags&valueFlagExported != 0
}

func (v Value) isRO() bool {
	return v.flags&(valueFlagRO) != 0
}

// These are package methods, not methods on Value, since the reflect.Value embeds a reflectlite.Value, so any
// methods added to reflectlite.Value are visible to the user.

func IsRO(v Value) bool {
	return v.isRO()
}

func MakeRO(v Value, ro bool) Value {
	if ro {
		v.flags |= valueFlagRO
	} else {
		v.flags &^= valueFlagRO
	}
	return v
}

func (v Value) checkRO() {
	if v.isRO() {
		panic("reflect: value is not settable")
	}
}

func Indirect(v Value) Value {
	if v.Kind() != Ptr {
		return v
	}
	return v.Elem()
}

//go:linkname composeInterface runtime.composeInterface
func composeInterface(unsafe.Pointer, unsafe.Pointer) interface{}

//go:linkname decomposeInterface runtime.decomposeInterface
func decomposeInterface(i interface{}) (unsafe.Pointer, unsafe.Pointer)

//go:linkname runtimeKeepAlive runtime.KeepAlive
func runtimeKeepAlive(x interface{})

func ValueOf(i interface{}) Value {
	typecode, value := decomposeInterface(i)
	return Value{
		typecode: (*RawType)(typecode),
		value:    value,
		flags:    valueFlagExported,
	}
}

// InterfaceData returns two unspecified words for an interface Value or panics.
// Deprecated: https://pkg.go.dev/reflect#Value.InterfaceData.
func (v Value) InterfaceData() [2]uintptr {
	if v.Kind() != Interface {
		panic(&ValueError{Method: "reflect.Value.InterfaceData", Kind: v.Kind()})
	}
	return *abi.Escape((*[2]uintptr)(v.value))
}

func (v Value) Interface() interface{} {
	if !v.isExported() {
		panic("reflect.Value.Interface: cannot return value obtained from unexported field or method")
	}
	return valueInterfaceUnsafe(v)
}

func TypeAssert[T any](v Value) (T, bool) {
	if v.typecode == nil {
		panic("reflect.TypeAssert: zero Value")
	}
	if !v.isExported() {
		// Do not allow access to unexported values via TypeAssert,
		// because they might be pointers that should not be
		// writable or methods or function that should not be callable.
		panic("reflect.TypeAssert: cannot return value obtained from unexported field or method")
	}

	typ := TypeFor[T]()

	// If v is an interface, return the element inside the interface.
	//
	// T is a concrete type and v is an interface. For example:
	//
	//	var v any = int(1)
	//	val := ValueOf(&v).Elem()
	//	TypeAssert[int](val) == val.Interface().(int)
	//
	// T is a interface and v is a non-nil interface value. For example:
	//
	//	var v any = &someError{}
	//	val := ValueOf(&v).Elem()
	//	TypeAssert[error](val) == val.Interface().(error)
	//
	// T is a interface and v is a nil interface value. For example:
	//
	//	var v error = nil
	//	val := ValueOf(&v).Elem()
	//	TypeAssert[error](val) == val.Interface().(error)
	if v.Kind() == Interface {
		val, ok := valueInterfaceUnsafe(v).(T)
		return val, ok
	}

	// If T is an interface and v is a concrete type. For example:
	//
	//	TypeAssert[any](ValueOf(1)) == ValueOf(1).Interface().(any)
	//	TypeAssert[error](ValueOf(&someError{})) == ValueOf(&someError{}).Interface().(error)
	if typ.Kind() == Interface {
		val, ok := valueInterfaceUnsafe(v).(T)
		return val, ok
	}

	// Both v and T must be concrete types.
	// The only way for an type-assertion to match is if the types are equal.
	if typ != v.typecode {
		var zero T
		return zero, false
	}
	if !v.isIndirect() && v.typecode.Size() <= unsafe.Sizeof(uintptr(0)) {
		return *(*T)(unsafe.Pointer(&v.value)), true
	}
	return *(*T)(v.value), true
}

// valueInterfaceUnsafe is used by the runtime to hash map keys.
func valueInterfaceUnsafe(v Value) interface{} {
	if v.typecode.Kind() == Interface {
		// The value itself is an interface. This can happen when getting the
		// value of a struct field of interface type, like this:
		//     type T struct {
		//         X interface{}
		//     }
		return *(*interface{})(v.value)
	}
	if v.isIndirect() && v.typecode.Size() <= unsafe.Sizeof(uintptr(0)) {
		// Value was indirect but must be put back directly in the interface
		// value.
		v.value = loadInlineValue(v.value, v.typecode)
	} else if v.isIndirect() {
		size := v.typecode.Size()
		value := alloc(size, v.typecode.gcLayout())
		memcpy(value, v.value, size)
		v.value = value
	}
	return composeInterface(unsafe.Pointer(v.typecode), v.value)
}

func (v Value) Type() Type {
	return v.typecode
}

// IsZero reports whether v is the zero value for its type.
// It panics if the argument is invalid.
func (v Value) IsZero() bool {
	switch v.Kind() {
	case Bool:
		return !v.Bool()
	case Int, Int8, Int16, Int32, Int64:
		return v.Int() == 0
	case Uint, Uint8, Uint16, Uint32, Uint64, Uintptr:
		return v.Uint() == 0
	case Float32, Float64:
		return v.Float() == 0
	case Complex64, Complex128:
		return v.Complex() == 0
	case Array:
		for i := 0; i < v.Len(); i++ {
			if !v.Index(i).IsZero() {
				return false
			}
		}
		return true
	case Chan, Func, Interface, Map, Pointer, Slice, UnsafePointer:
		return v.IsNil()
	case String:
		return v.Len() == 0
	case Struct:
		for i := 0; i < v.NumField(); i++ {
			if !v.Field(i).IsZero() && v.Type().Field(i).Name != "_" {
				return false
			}
		}
		return true
	default:
		// This should never happens, but will act as a safeguard for
		// later, as a default value doesn't makes sense here.
		panic(&ValueError{Method: "reflect.Value.IsZero", Kind: v.Kind()})
	}
}

// Internal function only, do not use.
//
// RawType returns the raw, underlying type code. It is used in the runtime
// package and needs to be exported for the runtime package to access it.
func (v Value) RawType() *RawType {
	return v.typecode
}

func (v Value) Kind() Kind {
	return v.typecode.Kind()
}

// IsNil returns whether the value is the nil value. It panics if the value Kind
// is not a channel, map, pointer, function, slice, or interface.
func (v Value) IsNil() bool {
	switch v.Kind() {
	case Chan, Map, Ptr, UnsafePointer:
		return v.pointer() == nil
	case Func:
		if v.value == nil {
			return true
		}
		fn := (*funcHeader)(v.value)
		return fn.Code == nil
	case Slice:
		if v.value == nil {
			return true
		}
		slice := (*sliceHeader)(v.value)
		return slice.data == nil
	case Interface:
		val := *(*interface{})(v.value)
		return val == nil
	default:
		panic(&ValueError{Method: "IsNil", Kind: v.Kind()})
	}
}

// Pointer returns the underlying pointer of the given value for the following
// types: chan, map, pointer, unsafe.Pointer, slice, func.
func (v Value) Pointer() uintptr {
	return uintptr(v.UnsafePointer())
}

// UnsafePointer returns the underlying pointer of the given value for the
// following types: chan, map, pointer, unsafe.Pointer, slice, func.
func (v Value) UnsafePointer() unsafe.Pointer {
	switch v.Kind() {
	case Chan, Map, Ptr, UnsafePointer:
		return v.pointer()
	case Slice:
		slice := (*sliceHeader)(v.value)
		return slice.data
	case Func:
		fn := (*funcHeader)(v.value)
		return fn.Code
	default:
		panic(&ValueError{Method: "UnsafePointer", Kind: v.Kind()})
	}
}

// pointer returns the underlying pointer represented by v.
// v.Kind() must be Ptr, Map, Chan, or UnsafePointer
func (v Value) pointer() unsafe.Pointer {
	if v.isIndirect() {
		return *(*unsafe.Pointer)(v.value)
	}
	return v.value
}

func (v Value) IsValid() bool {
	return v.typecode != nil
}

func (v Value) CanInterface() bool {
	return v.isExported() && !v.isRO()
}

func (v Value) CanAddr() bool {
	return v.flags&(valueFlagIndirect) == valueFlagIndirect
}

func (v Value) Comparable() bool {
	k := v.Kind()
	switch k {
	case Invalid:
		return false

	case Array:
		switch v.Type().Elem().Kind() {
		case Interface, Array, Struct:
			for i := 0; i < v.Type().Len(); i++ {
				if !v.Index(i).Comparable() {
					return false
				}
			}
			return true
		}
		return v.Type().Comparable()

	case Interface:
		return v.IsNil() || v.Elem().Comparable()

	case Struct:
		for i := 0; i < v.NumField(); i++ {
			if !v.Field(i).Comparable() {
				return false
			}
		}
		return true

	default:
		return v.Type().Comparable()
	}
}

// Equal reports true if v is equal to u.
// For two invalid values, Equal will report true.
// For an interface value, Equal will compare the value within the interface.
// Otherwise, If the values have different types, Equal will report false.
// Otherwise, for arrays and structs Equal will compare each element in order,
// and report false if it finds non-equal elements.
// During all comparisons, if values of the same type are compared,
// and the type is not comparable, Equal will panic.
//
// Copyright 2009 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.
func (v Value) Equal(u Value) bool {
	if v.Kind() == Interface {
		v = v.Elem()
	}
	if u.Kind() == Interface {
		u = u.Elem()
	}

	if !v.IsValid() || !u.IsValid() {
		return v.IsValid() == u.IsValid()
	}

	if v.Kind() != u.Kind() || v.Type() != u.Type() {
		return false
	}

	// Handle each Kind directly rather than calling valueInterface
	// to avoid allocating.
	switch v.Kind() {
	default:
		panic("reflect.Value.Equal: invalid Kind")
	case Bool:
		return v.Bool() == u.Bool()
	case Int, Int8, Int16, Int32, Int64:
		return v.Int() == u.Int()
	case Uint, Uint8, Uint16, Uint32, Uint64, Uintptr:
		return v.Uint() == u.Uint()
	case Float32, Float64:
		return v.Float() == u.Float()
	case Complex64, Complex128:
		return v.Complex() == u.Complex()
	case String:
		return v.String() == u.String()
	case Chan, Pointer, UnsafePointer:
		return v.Pointer() == u.Pointer()
	case Array:
		// u and v have the same type so they have the same length
		vl := v.Len()
		if vl == 0 {
			// panic on [0]func()
			if !v.Type().Elem().Comparable() {
				break
			}
			return true
		}
		for i := 0; i < vl; i++ {
			if !v.Index(i).Equal(u.Index(i)) {
				return false
			}
		}
		return true
	case Struct:
		// u and v have the same type so they have the same fields
		nf := v.NumField()
		for i := 0; i < nf; i++ {
			if !v.Field(i).Equal(u.Field(i)) {
				return false
			}
		}
		return true
	case Func, Map, Slice:
		break
	}
	panic("reflect.Value.Equal: values of type " + v.Type().String() + " are not comparable")
}

func (v Value) Addr() Value {
	if !v.CanAddr() {
		panic("reflect.Value.Addr of unaddressable value")
	}
	// Preserve flagRO instead of using v.flag.ro() so that
	// v.Addr().Elem() is equivalent to v (#32772)
	flags := v.flags & (valueFlagExported | valueFlagRO)
	return Value{
		typecode: pointerTo(v.typecode),
		value:    v.value,
		flags:    flags,
	}
}

func (v Value) UnsafeAddr() uintptr {
	return uintptr(v.Addr().UnsafePointer())
}

func (v Value) CanSet() bool {
	return v.flags&(valueFlagExported|valueFlagIndirect|valueFlagRO) == valueFlagExported|valueFlagIndirect
}

func (v Value) Bool() bool {
	switch v.Kind() {
	case Bool:
		if v.isIndirect() {
			return *((*bool)(v.value))
		} else {
			return uintptr(v.value) != 0
		}
	default:
		panic(&ValueError{Method: "Bool", Kind: v.Kind()})
	}
}

// CanInt reports whether Uint can be used without panicking.
func (v Value) CanInt() bool {
	switch v.Kind() {
	case Int, Int8, Int16, Int32, Int64:
		return true
	default:
		return false
	}
}

func (v Value) Int() int64 {
	switch v.Kind() {
	case Int:
		if v.isIndirect() || unsafe.Sizeof(int(0)) > unsafe.Sizeof(uintptr(0)) {
			return int64(*(*int)(v.value))
		} else {
			return int64(int(uintptr(v.value)))
		}
	case Int8:
		if v.isIndirect() {
			return int64(*(*int8)(v.value))
		} else {
			return int64(int8(uintptr(v.value)))
		}
	case Int16:
		if v.isIndirect() {
			return int64(*(*int16)(v.value))
		} else {
			return int64(int16(uintptr(v.value)))
		}
	case Int32:
		if v.isIndirect() || unsafe.Sizeof(int32(0)) > unsafe.Sizeof(uintptr(0)) {
			return int64(*(*int32)(v.value))
		} else {
			return int64(int32(uintptr(v.value)))
		}
	case Int64:
		if v.isIndirect() || unsafe.Sizeof(int64(0)) > unsafe.Sizeof(uintptr(0)) {
			return int64(*(*int64)(v.value))
		} else {
			return int64(int64(uintptr(v.value)))
		}
	default:
		panic(&ValueError{Method: "Int", Kind: v.Kind()})
	}
}

// CanUint reports whether Uint can be used without panicking.
func (v Value) CanUint() bool {
	switch v.Kind() {
	case Uint, Uint8, Uint16, Uint32, Uint64, Uintptr:
		return true
	default:
		return false
	}
}

func (v Value) Uint() uint64 {
	switch v.Kind() {
	case Uintptr:
		if v.isIndirect() {
			return uint64(*(*uintptr)(v.value))
		} else {
			return uint64(uintptr(v.value))
		}
	case Uint8:
		if v.isIndirect() {
			return uint64(*(*uint8)(v.value))
		} else {
			return uint64(uintptr(v.value))
		}
	case Uint16:
		if v.isIndirect() {
			return uint64(*(*uint16)(v.value))
		} else {
			return uint64(uintptr(v.value))
		}
	case Uint:
		if v.isIndirect() || unsafe.Sizeof(uint(0)) > unsafe.Sizeof(uintptr(0)) {
			return uint64(*(*uint)(v.value))
		} else {
			return uint64(uintptr(v.value))
		}
	case Uint32:
		if v.isIndirect() || unsafe.Sizeof(uint32(0)) > unsafe.Sizeof(uintptr(0)) {
			return uint64(*(*uint32)(v.value))
		} else {
			return uint64(uintptr(v.value))
		}
	case Uint64:
		if v.isIndirect() || unsafe.Sizeof(uint64(0)) > unsafe.Sizeof(uintptr(0)) {
			return uint64(*(*uint64)(v.value))
		} else {
			return uint64(uintptr(v.value))
		}
	default:
		panic(&ValueError{Method: "Uint", Kind: v.Kind()})
	}
}

// CanFloat reports whether Float can be used without panicking.
func (v Value) CanFloat() bool {
	switch v.Kind() {
	case Float32, Float64:
		return true
	default:
		return false
	}
}

func (v Value) Float32() float32 {
	switch v.Kind() {
	case Float32:
		if v.isIndirect() || unsafe.Sizeof(float32(0)) > unsafe.Sizeof(uintptr(0)) {
			// The float is stored as an external value on systems with 16-bit
			// pointers.
			return *(*float32)(v.value)
		} else {
			// The float is directly stored in the interface value on systems
			// with 32-bit and 64-bit pointers.
			return *(*float32)(unsafe.Pointer(&v.value))
		}

	case Float64:
		return float32(v.Float())

	}

	panic(&ValueError{Method: "Float", Kind: v.Kind()})
}

func (v Value) Float() float64 {
	switch v.Kind() {
	case Float32:
		if v.isIndirect() || unsafe.Sizeof(float32(0)) > unsafe.Sizeof(uintptr(0)) {
			// The float is stored as an external value on systems with 16-bit
			// pointers.
			return float64(*(*float32)(v.value))
		} else {
			// The float is directly stored in the interface value on systems
			// with 32-bit and 64-bit pointers.
			return float64(*(*float32)(unsafe.Pointer(&v.value)))
		}
	case Float64:
		if v.isIndirect() || unsafe.Sizeof(float64(0)) > unsafe.Sizeof(uintptr(0)) {
			// For systems with 16-bit and 32-bit pointers.
			return *(*float64)(v.value)
		} else {
			// The float is directly stored in the interface value on systems
			// with 64-bit pointers.
			return *(*float64)(unsafe.Pointer(&v.value))
		}
	default:
		panic(&ValueError{Method: "Float", Kind: v.Kind()})
	}
}

// CanComplex reports whether Complex can be used without panicking.
func (v Value) CanComplex() bool {
	switch v.Kind() {
	case Complex64, Complex128:
		return true
	default:
		return false
	}
}

func (v Value) Complex() complex128 {
	switch v.Kind() {
	case Complex64:
		if v.isIndirect() || unsafe.Sizeof(complex64(0)) > unsafe.Sizeof(uintptr(0)) {
			// The complex number is stored as an external value on systems with
			// 16-bit and 32-bit pointers.
			return complex128(*(*complex64)(v.value))
		} else {
			// The complex number is directly stored in the interface value on
			// systems with 64-bit pointers.
			return complex128(*(*complex64)(unsafe.Pointer(&v.value)))
		}
	case Complex128:
		// This is a 128-bit value, which is always stored as an external value.
		// It may be stored in the pointer directly on very uncommon
		// architectures with 128-bit pointers, however.
		return *(*complex128)(v.value)
	default:
		panic(&ValueError{Method: "Complex", Kind: v.Kind()})
	}
}

func (v Value) String() string {
	if !v.IsValid() {
		return "<invalid Value>"
	}
	switch v.Kind() {
	case String:
		// A string value is always bigger than a pointer as it is made of a
		// pointer and a length.
		return *(*string)(v.value)
	default:
		// Special case because of the special treatment of .String() in Go.
		return "<" + v.typecode.String() + " Value>"
	}
}

func (v Value) Bytes() []byte {
	switch v.Kind() {
	case Slice:
		if v.typecode.elem().Kind() != Uint8 {
			panic("reflect.Value.Bytes of non-byte slice")
		}
		return *(*[]byte)(v.value)

	case Array:
		if !v.isIndirect() {
			panic("reflect.Value.Bytes of unaddressable byte array")
		}

		if v.typecode.elem().Kind() != Uint8 {
			panic(&ValueError{Method: "Bytes", Kind: v.Kind()})
		}

		// Small inline arrays are not addressable, so we only have to
		// handle addressable arrays which will be stored as pointers
		// in v.value
		return unsafe.Slice((*byte)(v.value), v.Len())
	}

	panic(&ValueError{Method: "Bytes", Kind: v.Kind()})
}

func (v Value) Slice(i, j int) Value {
	// Like in Go, slicing an array or a slice gives a value that is not addressable.
	switch v.Kind() {
	case Slice:
		hdr := *(*sliceHeader)(v.value)
		i, j := uintptr(i), uintptr(j)

		if j < i || hdr.cap < j {
			panic("reflect.Value.Slice: slice index out of bounds")
		}

		elemSize := v.typecode.underlying().elem().Size()

		hdr.len = j - i
		hdr.cap = hdr.cap - i
		if hdr.cap > 0 {
			hdr.data = unsafe.Add(hdr.data, i*elemSize)
		}

		return Value{
			typecode: v.typecode,
			value:    unsafe.Pointer(&hdr),
			flags:    (v.flags & valueFlagExported) | v.flags.ro(),
		}

	case Array:
		v.checkAddressable()
		buf, length := buflen(v)
		i, j := uintptr(i), uintptr(j)
		if j < i || length < j {
			panic("reflect.Value.Slice: slice index out of bounds")
		}

		elemSize := v.typecode.underlying().elem().Size()

		var hdr sliceHeader
		hdr.len = j - i
		hdr.cap = length - i
		hdr.data = buf
		if hdr.cap > 0 {
			hdr.data = unsafe.Add(buf, i*elemSize)
		}

		sliceType := (*arrayType)(unsafe.Pointer(v.typecode.underlying())).slicePtr
		return Value{
			typecode: sliceType,
			value:    unsafe.Pointer(&hdr),
			flags:    (v.flags & valueFlagExported) | v.flags.ro(),
		}

	case String:
		str := *(*string)(v.value)
		if i < 0 || j < i || j > len(str) {
			panic("reflect.Value.Slice: string slice index out of bounds")
		}
		sliced := str[i:j]

		return Value{
			typecode: v.typecode,
			value:    unsafe.Pointer(&sliced),
			flags:    v.flags,
		}
	}

	panic(&ValueError{Method: "Slice", Kind: v.Kind()})
}

func (v Value) Slice3(i, j, k int) Value {
	// Like in Go, slicing an array or a slice gives a value that is not addressable.
	switch v.Kind() {
	case Slice:
		hdr := *(*sliceHeader)(v.value)
		i, j, k := uintptr(i), uintptr(j), uintptr(k)
		if j < i || k < j || hdr.cap < k {
			panic("reflect.Value.Slice3: slice index out of bounds")
		}

		elemSize := v.typecode.underlying().elem().Size()

		hdr.len = j - i
		hdr.cap = k - i
		if k > i {
			hdr.data = unsafe.Add(hdr.data, i*elemSize)
		}

		return Value{
			typecode: v.typecode,
			value:    unsafe.Pointer(&hdr),
			flags:    (v.flags & valueFlagExported) | v.flags.ro(),
		}

	case Array:
		v.checkAddressable()
		buf, length := buflen(v)
		i, j, k := uintptr(i), uintptr(j), uintptr(k)
		if j < i || k < j || length < k {
			panic("reflect.Value.Slice3: slice index out of bounds")
		}

		elemSize := v.typecode.underlying().elem().Size()

		var hdr sliceHeader
		hdr.len = j - i
		hdr.cap = k - i
		hdr.data = buf
		if k > i {
			hdr.data = unsafe.Add(buf, i*elemSize)
		}

		sliceType := (*arrayType)(unsafe.Pointer(v.typecode.underlying())).slicePtr
		return Value{
			typecode: sliceType,
			value:    unsafe.Pointer(&hdr),
			flags:    (v.flags & valueFlagExported) | v.flags.ro(),
		}
	}

	panic(&ValueError{Method: "reflect.Value.Slice3", Kind: v.Kind()})
}

//go:linkname maplen runtime.hashmapLen
func maplen(p unsafe.Pointer) int

//go:linkname chanlen runtime.chanLen
func chanlen(p unsafe.Pointer) int

// Len returns the length of this value for slices, strings, arrays, channels,
// and maps. For other types, it panics.
func (v Value) Len() int {
	switch v.typecode.Kind() {
	case Array:
		return v.typecode.Len()
	case Ptr:
		if v.typecode.elem().Kind() == Array {
			return v.typecode.elem().Len()
		}
		panic("reflect: call of reflect.Value.Len on ptr to non-array Value")
	case Chan:
		return chanlen(v.pointer())
	case Map:
		return maplen(v.pointer())
	case Slice:
		return int((*sliceHeader)(v.value).len)
	case String:
		return len(*(*string)(v.value))
	default:
		panic(&ValueError{Method: "Len", Kind: v.Kind()})
	}
}

//go:linkname chancap runtime.chanCap
func chancap(p unsafe.Pointer) int

// Cap returns the capacity of this value for arrays, channels and slices.
// For other types, it panics.
func (v Value) Cap() int {
	switch v.typecode.Kind() {
	case Array:
		return v.typecode.Len()
	case Ptr:
		if v.typecode.elem().Kind() == Array {
			return v.typecode.elem().Len()
		}
		panic("reflect: call of reflect.Value.Cap on ptr to non-array Value")
	case Chan:
		return chancap(v.pointer())
	case Slice:
		return int((*sliceHeader)(v.value).cap)
	default:
		panic(&ValueError{Method: "Cap", Kind: v.Kind()})
	}
}

//go:linkname mapclear runtime.hashmapClear
func mapclear(p unsafe.Pointer)

// Clear clears the contents of a map or zeros the contents of a slice
//
// It panics if v's Kind is not Map or Slice.
func (v Value) Clear() {
	switch v.typecode.Kind() {
	case Map:
		mapclear(v.pointer())
	case Slice:
		hdr := (*sliceHeader)(v.value)
		elemSize := v.typecode.underlying().elem().Size()
		memzero(hdr.data, elemSize*hdr.len)
	default:
		panic(&ValueError{Method: "Clear", Kind: v.Kind()})
	}
}

// NumField returns the number of fields of this struct. It panics for other
// value types.
func (v Value) NumField() int {
	if v.Kind() != Struct {
		panic(&ValueError{Method: "NumField", Kind: v.Kind()})
	}
	return v.typecode.NumField()
}

func (v Value) Elem() Value {
	switch v.Kind() {
	case Ptr:
		ptr := v.pointer()
		if ptr == nil {
			return Value{}
		}
		// Like in Go, keep the RO flags: a value read through an unexported
		// pointer field stays read-only.
		flags := v.flags&(valueFlagExported|valueFlagRO) | valueFlagIndirect
		return Value{
			typecode: v.typecode.elem(),
			value:    ptr,
			flags:    flags,
		}
	case Interface:
		typecode, value := decomposeInterface(*(*interface{})(v.value))
		return Value{
			typecode: (*RawType)(typecode),
			value:    value,
			flags:    v.flags &^ valueFlagIndirect,
		}
	default:
		panic(&ValueError{Method: "Elem", Kind: v.Kind()})
	}
}

// Field returns the value of the i'th field of this struct.
func (v Value) Field(i int) Value {
	if v.Kind() != Struct {
		panic(&ValueError{Method: "Field", Kind: v.Kind()})
	}
	_, field := v.typecode.rawFieldDescriptor(i)
	fieldFlags, _, offset := field.decode()

	// Copy flags but clear EmbedRO; we're not an embedded field anymore
	flags := v.flags & ^valueFlagEmbedRO
	if fieldFlags&structFieldFlagIsExported == 0 {
		// Clear exported flag even if the parent was exported.
		flags &^= valueFlagExported

		// Update the RO flag
		if fieldFlags&structFieldFlagAnonymous != 0 {
			// Embedded field
			flags |= valueFlagEmbedRO
		} else {
			flags |= valueFlagStickyRO
		}
	} else {
		// Parent field may not have been exported but we are
		flags |= valueFlagExported
	}

	size := v.typecode.Size()
	fieldType := field.fieldType
	fieldSize := fieldType.Size()
	if v.isIndirect() || fieldSize > unsafe.Sizeof(uintptr(0)) {
		// v.value was already a pointer to the value and it should stay that
		// way.
		return Value{
			flags:    flags,
			typecode: fieldType,
			value:    unsafe.Add(v.value, uintptr(offset)),
		}
	}

	// The fieldSize is smaller than uintptr, which means that the value will
	// have to be stored directly in the interface value.

	if fieldSize == 0 {
		// The struct field is zero sized.
		// This is a rare situation, but because it's undefined behavior
		// to shift the size of the value (zeroing the value), handle this
		// situation explicitly.
		return Value{
			flags:    flags,
			typecode: fieldType,
			value:    unsafe.Pointer(nil),
		}
	}

	if size > unsafe.Sizeof(uintptr(0)) {
		// The value was not stored in the interface before but will be
		// afterwards, so load the value (from the correct offset) and return
		// it.
		ptr := unsafe.Add(v.value, uintptr(offset))
		value := loadInlineValue(ptr, fieldType)
		return Value{
			flags:    flags &^ valueFlagIndirect,
			typecode: fieldType,
			value:    value,
		}
	}

	// The value was already stored directly in the interface and it still
	// is. Cut out the part of the value that we need.
	value := loadInlineValue(unsafe.Add(unsafe.Pointer(&v.value), offset), fieldType)
	return Value{
		flags:    flags,
		typecode: fieldType,
		value:    value,
	}
}

var uint8Type = TypeOf(uint8(0)).(*RawType)

func (v Value) Index(i int) Value {
	switch v.Kind() {
	case Slice:
		// Extract an element from the slice.
		slice := *(*sliceHeader)(v.value)
		if uint(i) >= uint(slice.len) {
			panic("reflect: slice index out of range")
		}
		flags := (v.flags & (valueFlagExported | valueFlagIndirect)) | valueFlagIndirect | v.flags.ro()
		elem := Value{
			typecode: v.typecode.elem(),
			flags:    flags,
		}
		elem.value = unsafe.Add(slice.data, elem.typecode.Size()*uintptr(i)) // pointer to new value
		return elem
	case String:
		// Extract a character from a string.
		// A string is never stored directly in the interface, but always as a
		// pointer to the string value.
		// Keeping valueFlagExported if set, but don't set valueFlagIndirect
		// otherwise CanSet will return true for string elements (which is bad,
		// strings are read-only).
		s := *(*string)(v.value)
		return Value{
			typecode: uint8Type,
			value:    unsafe.Pointer(uintptr(s[i])),
			flags:    v.flags & valueFlagExported,
		}
	case Array:
		if uint(i) >= uint(v.Len()) {
			panic("reflect: array index out of range")
		}
		// Extract an element from the array.
		elemType := v.typecode.elem()
		elemSize := elemType.Size()
		size := v.typecode.Size()
		if size == 0 {
			// The element size is 0 and/or the length of the array is 0.
			return Value{
				typecode: v.typecode.elem(),
				flags:    v.flags,
			}
		}
		if elemSize > unsafe.Sizeof(uintptr(0)) {
			// The resulting value doesn't fit in a pointer so must be
			// indirect. Also, because size != 0 this implies that the array
			// length must be != 0, and thus that the total size is at least
			// elemSize.
			addr := unsafe.Add(v.value, elemSize*uintptr(i)) // pointer to new value
			return Value{
				typecode: v.typecode.elem(),
				flags:    v.flags,
				value:    addr,
			}
		}

		if size > unsafe.Sizeof(uintptr(0)) || v.isIndirect() {
			// The element fits in a pointer, but the array is not stored in the pointer directly.
			// Load the value from the pointer.
			addr := unsafe.Add(v.value, elemSize*uintptr(i)) // pointer to new value
			value := addr
			if !v.isIndirect() {
				// Use a pointer to the value (don't load the value) if the
				// 'indirect' flag is set.
				value = loadInlineValue(addr, elemType)
			}
			return Value{
				typecode: v.typecode.elem(),
				flags:    v.flags,
				value:    value,
			}
		}

		offset := elemSize * uintptr(i)
		return Value{
			typecode: v.typecode.elem(),
			flags:    v.flags,
			value:    loadInlineValue(unsafe.Add(unsafe.Pointer(&v.value), offset), elemType),
		}
	default:
		panic(&ValueError{Method: "Index", Kind: v.Kind()})
	}
}

func (v Value) NumMethod() int {
	if v.typecode == nil {
		panic(&ValueError{Method: "reflect.Value.NumMethod", Kind: Invalid})
	}
	return v.typecode.NumMethod()
}

// OverflowFloat reports whether the float64 x cannot be represented by v's type.
// It panics if v's Kind is not Float32 or Float64.
func (v Value) OverflowFloat(x float64) bool {
	k := v.Kind()
	switch k {
	case Float32:
		return overflowFloat32(x)
	case Float64:
		return false
	}
	panic(&ValueError{Method: "reflect.Value.OverflowFloat", Kind: v.Kind()})
}

// OverflowComplex reports whether the complex128 x cannot be represented by v's type.
func (v Value) OverflowComplex(x complex128) bool {
	switch v.Kind() {
	case Complex64:
		return overflowFloat32(real(x)) || overflowFloat32(imag(x))
	case Complex128:
		return false
	}
	panic(&ValueError{Method: "reflect.Value.OverflowComplex", Kind: v.Kind()})
}

func overflowFloat32(x float64) bool {
	if x < 0 {
		x = -x
	}
	return math.MaxFloat32 < x && x <= math.MaxFloat64
}

func (v Value) MapKeys() []Value {
	if v.Kind() != Map {
		panic(&ValueError{Method: "MapKeys", Kind: v.Kind()})
	}

	// empty map
	if v.Len() == 0 {
		return nil
	}

	keys := make([]Value, 0, v.Len())

	it := hashmapNewIterator()
	k := New(v.typecode.Key())
	e := New(v.typecode.Elem())

	for hashmapNext(v.pointer(), it, k.value, e.value) {
		keys = append(keys, k.Elem())
		k = New(v.typecode.Key())
	}

	return keys
}

//go:linkname hashmapStringGet runtime.hashmapStringGet
func hashmapStringGet(m unsafe.Pointer, key string, value unsafe.Pointer, valueSize uintptr) bool

//go:linkname hashmapBinaryGet runtime.hashmapBinaryGet
func hashmapBinaryGet(m unsafe.Pointer, key, value unsafe.Pointer, valueSize uintptr) bool

//go:linkname hashmapGenericGet runtime.hashmapGenericGet
func hashmapGenericGet(m unsafe.Pointer, key, value unsafe.Pointer, valueSize uintptr) bool

// genericKeyPtr returns a pointer to key data suitable for passing to the
// hashmapGeneric* functions. When the map's key type is an interface,
// special handling is needed: if the key Value already holds an interface
// (e.g. from MapKeys iteration), its memory already contains the
// {typecode, data} pair the hashmap expects, so we use it directly.
// If the key is a concrete type being assigned to an interface-keyed map,
// we compose the interface first.
func genericKeyPtr(vkey *RawType, key Value) unsafe.Pointer {
	if vkey.Kind() == Interface {
		if key.Kind() == Interface {
			// Key is already an interface value stored indirectly;
			// key.value points to {typecode, data}.
			return key.value
		}
		// Concrete value being used as an interface key.
		// For small addressable values, key.value is a pointer to
		// the data, but the interface value field stores the data
		// directly; load it using the same endian-safe approach as
		// valueInterfaceUnsafe.
		val := key.value
		if key.isIndirect() && key.typecode.Size() <= unsafe.Sizeof(uintptr(0)) {
			val = loadInlineValue(key.value, key.typecode)
		}
		intf := composeInterface(unsafe.Pointer(key.typecode), val)
		return unsafe.Pointer(&intf)
	}
	if key.isIndirect() || key.typecode.Size() > unsafe.Sizeof(uintptr(0)) {
		return key.value
	}
	return unsafe.Pointer(&key.value)
}
func (v Value) MapIndex(key Value) Value {
	if v.Kind() != Map {
		panic(&ValueError{Method: "MapIndex", Kind: v.Kind()})
	}

	vkey := v.typecode.key()

	// compare key type with actual key type of map
	if !key.typecode.AssignableTo(vkey) {
		panic("reflect.Value.MapIndex: value of type " + key.typecode.String() + " is not assignable to type " + vkey.String())
	}

	elemType := v.typecode.Elem()
	elem := New(elemType)

	if vkey.Kind() == String {
		if ok := hashmapStringGet(v.pointer(), *(*string)(key.value), elem.value, elemType.Size()); !ok {
			return Value{}
		}
		return elem.Elem()
	} else if vkey.isBinary() {
		var keyptr unsafe.Pointer
		if key.isIndirect() || key.typecode.Size() > unsafe.Sizeof(uintptr(0)) {
			keyptr = key.value
		} else {
			keyptr = unsafe.Pointer(&key.value)
		}
		if ok := hashmapBinaryGet(v.pointer(), keyptr, elem.value, elemType.Size()); !ok {
			return Value{}
		}
		return elem.Elem()
	} else {
		// Compiler-generated hash/equal path: keys are stored at their
		// actual type. Use hashmapGenericGet which dispatches through the
		// map's own keyHash/keyEqual function pointers.
		keyptr := genericKeyPtr(vkey, key)
		if ok := hashmapGenericGet(v.pointer(), keyptr, elem.value, elemType.Size()); !ok {
			return Value{}
		}
		return elem.Elem()
	}
}

//go:linkname hashmapNewIterator runtime.hashmapNewIterator
func hashmapNewIterator() unsafe.Pointer

//go:linkname hashmapResetIterator runtime.hashmapResetIterator
func hashmapResetIterator(it unsafe.Pointer) unsafe.Pointer

//go:linkname hashmapNext runtime.hashmapNext
func hashmapNext(m unsafe.Pointer, it unsafe.Pointer, key, value unsafe.Pointer) bool

func (v Value) MapRange() *MapIter {
	iter := &MapIter{}
	iter.Reset(v)
	return iter
}

type MapIter struct {
	m   Value
	it  unsafe.Pointer
	key Value
	val Value

	started bool
	valid   bool
}

func (it *MapIter) Key() Value {
	if !it.started {
		panic("reflect: MapIter.Key called before Next")
	}
	if !it.valid {
		panic("reflect: MapIter.Key called on exhausted iterator")
	}

	key := it.key.Elem()
	key.flags |= it.m.flags & valueFlagRO
	return key
}

func (v Value) SetIterKey(iter *MapIter) {
	if !iter.started {
		panic("reflect: Value.SetIterKey called before Next")
	}
	if !iter.valid {
		panic("reflect: Value.SetIterKey called on exhausted iterator")
	}
	if !v.isIndirect() {
		panic("reflect.Value.SetIterKey using unaddressable value")
	}
	if v.isRO() || iter.m.isRO() {
		panic("reflect.Value.SetIterKey using value obtained using unexported field")
	}
	key := iter.key.Elem()
	if !key.typecode.AssignableTo(v.typecode) {
		panic("reflect.Value.SetIterKey: value of type " + key.typecode.String() + " is not assignable to type " + v.typecode.String())
	}
	v.Set(key)
}

func (it *MapIter) Value() Value {
	if !it.started {
		panic("reflect: MapIter.Value called before Next")
	}
	if !it.valid {
		panic("reflect: MapIter.Value called on exhausted iterator")
	}

	value := it.val.Elem()
	value.flags |= it.m.flags & valueFlagRO
	return value
}

func (v Value) SetIterValue(iter *MapIter) {
	if !iter.started {
		panic("reflect: Value.SetIterValue called before Next")
	}
	if !iter.valid {
		panic("reflect: Value.SetIterValue called on exhausted iterator")
	}
	if !v.isIndirect() {
		panic("reflect.Value.SetIterValue using unaddressable value")
	}
	if v.isRO() || iter.m.isRO() {
		panic("reflect.Value.SetIterValue using value obtained using unexported field")
	}
	value := iter.val.Elem()
	if !value.typecode.AssignableTo(v.typecode) {
		panic("reflect.Value.SetIterValue: value of type " + value.typecode.String() + " is not assignable to type " + v.typecode.String())
	}
	v.Set(value)
}

func (it *MapIter) Next() bool {
	if !it.m.IsValid() {
		panic("reflect: MapIter.Next called on an iterator that does not have an associated map Value")
	}
	if it.started && !it.valid {
		panic("reflect: MapIter.Next called on exhausted iterator")
	}
	it.key = New(it.m.typecode.Key())
	it.val = New(it.m.typecode.Elem())

	it.started = true
	it.valid = hashmapNext(it.m.pointer(), it.it, it.key.value, it.val.value)
	return it.valid
}

func (iter *MapIter) Reset(v Value) {
	if v.IsValid() && v.Kind() != Map {
		panic(&ValueError{Method: "MapRange", Kind: v.Kind()})
	}

	if v.IsValid() || iter.it != nil {
		iter.it = hashmapResetIterator(iter.it)
	}
	iter.m = v
	iter.key = Value{}
	iter.val = Value{}
	iter.started = false
	iter.valid = false
}

func (v Value) Set(x Value) {
	if !v.isIndirect() {
		panic("reflect.Value.Set using unaddressable value")
	}
	if v.isRO() {
		panic("reflect: reflect.Value.Set using value obtained using unexported field")
	}
	if !x.IsValid() {
		panic(&ValueError{Method: "reflect.Value.Set", Kind: Invalid})
	}
	if !x.isExported() || x.isRO() {
		panic("reflect: reflect.Value.Set using value obtained using unexported field")
	}
	if !x.typecode.AssignableTo(v.typecode) {
		panic("reflect.Value.Set: value of type " + x.typecode.String() + " is not assignable to type " + v.typecode.String())
	}

	if v.typecode.Kind() == Interface && x.typecode.Kind() != Interface {
		// move the value of x back into the interface, if possible
		if x.isIndirect() && x.typecode.Size() <= unsafe.Sizeof(uintptr(0)) {
			x.value = loadInlineValue(x.value, x.typecode)
		}

		intf := composeInterface(unsafe.Pointer(x.typecode), x.value)
		x = Value{
			typecode: v.typecode,
			value:    unsafe.Pointer(&intf),
		}
	}

	size := v.typecode.Size()
	if size <= unsafe.Sizeof(uintptr(0)) && !x.isIndirect() {
		memcpy(v.value, x.inlineValuePointer(), size)
	} else {
		memcpy(v.value, x.value, size)
	}
}

func (v Value) SetZero() {
	v.checkAddressable()
	v.checkRO()
	size := v.typecode.Size()
	memzero(v.value, size)
}

func (v Value) SetBool(x bool) {
	v.checkAddressable()
	v.checkRO()
	switch v.Kind() {
	case Bool:
		*(*bool)(v.value) = x
	default:
		panic(&ValueError{Method: "SetBool", Kind: v.Kind()})
	}
}

func (v Value) SetInt(x int64) {
	v.checkAddressable()
	v.checkRO()
	switch v.Kind() {
	case Int:
		*(*int)(v.value) = int(x)
	case Int8:
		*(*int8)(v.value) = int8(x)
	case Int16:
		*(*int16)(v.value) = int16(x)
	case Int32:
		*(*int32)(v.value) = int32(x)
	case Int64:
		*(*int64)(v.value) = x
	default:
		panic(&ValueError{Method: "SetInt", Kind: v.Kind()})
	}
}

func (v Value) SetUint(x uint64) {
	if !v.isIndirect() {
		panic("reflect.Value.SetUint using unaddressable value")
	}
	v.checkRO()
	switch v.Kind() {
	case Uint:
		*(*uint)(v.value) = uint(x)
	case Uint8:
		*(*uint8)(v.value) = uint8(x)
	case Uint16:
		*(*uint16)(v.value) = uint16(x)
	case Uint32:
		*(*uint32)(v.value) = uint32(x)
	case Uint64:
		*(*uint64)(v.value) = x
	case Uintptr:
		*(*uintptr)(v.value) = uintptr(x)
	default:
		panic(&ValueError{Method: "SetUint", Kind: v.Kind()})
	}
}

func (v Value) SetFloat(x float64) {
	v.checkAddressable()
	v.checkRO()
	switch v.Kind() {
	case Float32:
		*(*float32)(v.value) = float32(x)
	case Float64:
		*(*float64)(v.value) = x
	default:
		panic(&ValueError{Method: "SetFloat", Kind: v.Kind()})
	}
}

func (v Value) SetComplex(x complex128) {
	v.checkAddressable()
	v.checkRO()
	switch v.Kind() {
	case Complex64:
		*(*complex64)(v.value) = complex64(x)
	case Complex128:
		*(*complex128)(v.value) = x
	default:
		panic(&ValueError{Method: "SetComplex", Kind: v.Kind()})
	}
}

func (v Value) SetPointer(x unsafe.Pointer) {
	v.checkAddressable()
	v.checkRO()
	if v.Kind() != UnsafePointer {
		panic(&ValueError{Method: "reflect.Value.SetPointer", Kind: v.Kind()})
	}
	*(*unsafe.Pointer)(v.value) = x
}

func (v Value) SetString(x string) {
	v.checkAddressable()
	v.checkRO()
	switch v.Kind() {
	case String:
		*(*string)(v.value) = x
	default:
		panic(&ValueError{Method: "SetString", Kind: v.Kind()})
	}
}

func (v Value) SetBytes(x []byte) {
	if !v.isIndirect() {
		panic("reflect.Value.SetBytes using unaddressable value")
	}
	v.checkRO()
	if v.typecode.Kind() != Slice || v.typecode.elem().Kind() != Uint8 {
		panic("reflect.Value.SetBytes called on not []byte")
	}

	// copy the header contents over
	*(*[]byte)(v.value) = x
}

func (v Value) SetCap(n int) {
	if v.typecode.Kind() != Slice {
		panic(&ValueError{Method: "reflect.Value.SetCap", Kind: v.Kind()})
	}
	v.checkAddressable()
	v.checkRO()
	hdr := (*sliceHeader)(v.value)
	if int(uintptr(n)) != n || uintptr(n) < hdr.len || uintptr(n) > hdr.cap {
		panic("reflect.Value.SetCap: slice capacity out of range")
	}
	hdr.cap = uintptr(n)
}

func (v Value) SetLen(n int) {
	if v.typecode.Kind() != Slice {
		panic(&ValueError{Method: "reflect.Value.SetLen", Kind: v.Kind()})
	}
	v.checkAddressable()
	v.checkRO()
	hdr := (*sliceHeader)(v.value)
	if int(uintptr(n)) != n || uintptr(n) > hdr.cap {
		panic("reflect.Value.SetLen: slice length out of range")
	}
	hdr.len = uintptr(n)
}

func (v Value) checkAddressable() {
	if !v.isIndirect() {
		panic("reflect: value is not addressable")
	}
}

// OverflowInt reports whether the int64 x cannot be represented by v's type.
// It panics if v's Kind is not Int, Int8, Int16, Int32, or Int64.
func (v Value) OverflowInt(x int64) bool {
	switch v.Kind() {
	case Int, Int8, Int16, Int32, Int64:
		bitSize := v.typecode.Size() * 8
		trunc := (x << (64 - bitSize)) >> (64 - bitSize)
		return x != trunc
	}
	panic(&ValueError{Method: "reflect.Value.OverflowInt", Kind: v.Kind()})
}

// OverflowUint reports whether the uint64 x cannot be represented by v's type.
// It panics if v's Kind is not Uint, Uintptr, Uint8, Uint16, Uint32, or Uint64.
func (v Value) OverflowUint(x uint64) bool {
	k := v.Kind()
	switch k {
	case Uint, Uintptr, Uint8, Uint16, Uint32, Uint64:
		bitSize := v.typecode.Size() * 8
		trunc := (x << (64 - bitSize)) >> (64 - bitSize)
		return x != trunc
	}
	panic(&ValueError{Method: "reflect.Value.OverflowUint", Kind: v.Kind()})
}

func (v Value) CanConvert(t Type) bool {
	if v.typecode == nil {
		panic(&ValueError{Method: "reflect.Value.Type", Kind: Invalid})
	}
	target := t.(*RawType)
	if !v.typecode.ConvertibleTo(target) {
		return false
	}
	if v.Kind() == Slice {
		if target.Kind() == Array {
			return target.Len() <= v.Len()
		}
		if target.Kind() == Pointer && target.elem().Kind() == Array {
			return target.elem().Len() <= v.Len()
		}
	}
	return true
}

func (v Value) Convert(t Type) Value {
	if v, ok := convertOp(v, t); ok {
		return v
	}

	target := t.(*RawType)
	if v.Kind() == Slice {
		array := target
		targetName := "array"
		if target.Kind() == Pointer {
			array = target.elem()
			targetName = "pointer to array"
		}
		if array.Kind() == Array && v.typecode.elem() == array.elem() && v.Len() < array.Len() {
			panic("reflect: cannot convert slice with length " + itoa.Itoa(v.Len()) +
				" to " + targetName + " with length " + itoa.Itoa(array.Len()))
		}
	}

	panic("reflect.Value.Convert: value of type " + v.typecode.String() + " cannot be converted to type " + t.String())
}

func convertOp(src Value, typ Type) (Value, bool) {

	// Easy check first.  Do we even need to do anything?
	if src.typecode.underlying() == typ.(*RawType).underlying() {
		return cvtDirect(src, typ.(*RawType)), true
	}

	if rtype := typ.(*RawType); rtype.Kind() == Interface && src.typecode.Implements(rtype) {
		var iface interface{}
		if src.Kind() == Interface {
			iface = *(*interface{})(src.value)
		} else {
			value := cvtDirect(src, src.typecode)
			iface = composeInterface(unsafe.Pointer(src.typecode), value.value)
		}
		return Value{
			typecode: rtype,
			value:    unsafe.Pointer(&iface),
			flags:    src.flags & (valueFlagExported | valueFlagRO),
		}, true
	}

	switch src.Kind() {
	case Int, Int8, Int16, Int32, Int64:
		switch rtype := typ.(*RawType); rtype.Kind() {
		case Int, Int8, Int16, Int32, Int64, Uint, Uint8, Uint16, Uint32, Uint64, Uintptr:
			return cvtInt(src, rtype), true
		case Float32, Float64:
			return cvtIntFloat(src, rtype), true
		case String:
			return cvtIntString(src, rtype), true
		}

	case Uint, Uint8, Uint16, Uint32, Uint64, Uintptr:
		switch rtype := typ.(*RawType); rtype.Kind() {
		case Int, Int8, Int16, Int32, Int64, Uint, Uint8, Uint16, Uint32, Uint64, Uintptr:
			return cvtUint(src, rtype), true
		case Float32, Float64:
			return cvtUintFloat(src, rtype), true
		case String:
			return cvtUintString(src, rtype), true
		}

	case Float32, Float64:
		switch rtype := typ.(*RawType); rtype.Kind() {
		case Int, Int8, Int16, Int32, Int64:
			return cvtFloatInt(src, rtype), true
		case Uint, Uint8, Uint16, Uint32, Uint64, Uintptr:
			return cvtFloatUint(src, rtype), true
		case Float32, Float64:
			return cvtFloat(src, rtype), true
		}

	case Complex64, Complex128:
		switch rtype := typ.(*RawType); rtype.Kind() {
		case Complex64, Complex128:
			return cvtComplex(src, rtype), true
		}

	case Slice:
		switch rtype := typ.(*RawType); rtype.Kind() {
		case Array:
			if src.typecode.elem() == rtype.elem() && rtype.Len() <= src.Len() {
				size := rtype.Size()
				var value unsafe.Pointer
				if size <= unsafe.Sizeof(uintptr(0)) {
					value = loadInlineValue((*sliceHeader)(src.value).data, rtype)
				} else {
					value = alloc(size, rtype.gcLayout())
					memcpy(value, (*sliceHeader)(src.value).data, size)
				}
				return Value{
					typecode: rtype,
					value:    value,
					flags:    src.flags & (valueFlagExported | valueFlagRO),
				}, true
			}
		case Pointer:
			if rtype.Elem().Kind() == Array {
				if src.typecode.elem() == rtype.elem().elem() && rtype.elem().Len() <= src.Len() {
					return Value{
						typecode: rtype,
						value:    (*sliceHeader)(src.value).data,
						flags:    src.flags & (valueFlagExported | valueFlagRO),
					}, true
				}
			}
		case String:
			switch src.Type().Elem().Kind() {
			case Uint8:
				return cvtBytesString(src, rtype), true
			case Int32:
				return cvtRunesString(src, rtype), true
			}
		}

	case String:
		rtype := typ.(*RawType)
		if typ.Kind() == Slice {
			switch typ.Elem().Kind() {
			case Uint8:
				return cvtStringBytes(src, rtype), true
			case Int32:
				return cvtStringRunes(src, rtype), true
			}
		}

	case Pointer:
		rtype := typ.(*RawType)
		if rtype.Kind() == Pointer && !src.typecode.isNamed() && !rtype.isNamed() &&
			haveIdenticalUnderlyingType(src.typecode.elem(), rtype.elem(), false) {
			return cvtDirect(src, rtype), true
		}

	case Chan:
		rtype := typ.(*RawType)
		if rtype.Kind() == Chan && src.typecode.underlying().ChanDir() == BothDir &&
			(!src.typecode.isNamed() || !rtype.isNamed()) && src.typecode.elem() == rtype.elem() {
			return cvtDirect(src, rtype), true
		}
	}

	if haveIdenticalUnderlyingType(src.typecode, typ.(*RawType), false) {
		return cvtDirect(src, typ.(*RawType)), true
	}

	return Value{}, false
}

func cvtInt(v Value, t *RawType) Value {
	return makeInt(v.flags, uint64(v.Int()), t)
}

func cvtUint(v Value, t *RawType) Value {
	return makeInt(v.flags, v.Uint(), t)
}

func cvtIntFloat(v Value, t *RawType) Value {
	return makeFloat(v.flags, float64(v.Int()), t)
}

func cvtUintFloat(v Value, t *RawType) Value {
	return makeFloat(v.flags, float64(v.Uint()), t)
}

func cvtFloatInt(v Value, t *RawType) Value {
	return makeInt(v.flags, uint64(int64(v.Float())), t)
}

func cvtFloatUint(v Value, t *RawType) Value {
	return makeInt(v.flags, uint64(v.Float()), t)
}

func cvtFloat(v Value, t *RawType) Value {
	if v.Type().Kind() == Float32 && t.Kind() == Float32 {
		// Don't do any conversion if both types have underlying type float32.
		// This avoids converting to float64 and back, which will
		// convert a signaling NaN to a quiet NaN. See issue 36400.
		return makeFloat32(v.flags, v.Float32(), t)
	}
	return makeFloat(v.flags, v.Float(), t)
}

func cvtDirect(v Value, t *RawType) Value {
	value := v.value
	if v.isIndirect() {
		size := v.typecode.Size()
		if size <= unsafe.Sizeof(uintptr(0)) {
			value = loadInlineValue(value, t)
		} else {
			value = alloc(size, v.typecode.gcLayout())
			memcpy(value, v.value, size)
		}
	}
	return Value{
		typecode: t,
		value:    value,
		flags:    v.flags &^ valueFlagIndirect,
	}
}

func cvtComplex(v Value, t *RawType) Value {
	return makeComplex(v.flags, v.Complex(), t)
}

//go:linkname stringToBytes runtime.stringToBytes
func stringToBytes(x string) []byte

func cvtStringBytes(v Value, t *RawType) Value {
	b := stringToBytes(*(*string)(v.value))
	return Value{
		typecode: t,
		value:    unsafe.Pointer(&b),
		flags:    v.flags,
	}
}

//go:linkname stringFromBytes runtime.stringFromBytes
func stringFromBytes(x []byte) string

func cvtBytesString(v Value, t *RawType) Value {
	s := stringFromBytes(*(*[]byte)(v.value))
	return Value{
		typecode: t,
		value:    unsafe.Pointer(&s),
		flags:    v.flags,
	}
}

func makeInt(flags valueFlags, bits uint64, t *RawType) Value {
	size := t.Size()

	v := Value{
		typecode: t,
		flags:    flags,
	}

	ptr := unsafe.Pointer(&v.value)
	if size > unsafe.Sizeof(uintptr(0)) {
		ptr = alloc(size, gclayout.NoPtrs.AsPtr())
		v.value = ptr
	}

	switch size {
	case 1:
		*(*uint8)(ptr) = uint8(bits)
	case 2:
		*(*uint16)(ptr) = uint16(bits)
	case 4:
		*(*uint32)(ptr) = uint32(bits)
	case 8:
		*(*uint64)(ptr) = bits
	}
	return v
}

func makeFloat(flags valueFlags, f float64, t *RawType) Value {
	size := t.Size()

	v := Value{
		typecode: t,
		flags:    flags,
	}

	ptr := unsafe.Pointer(&v.value)
	if size > unsafe.Sizeof(uintptr(0)) {
		ptr = alloc(size, gclayout.NoPtrs.AsPtr())
		v.value = ptr
	}

	switch size {
	case 4:
		*(*float32)(ptr) = float32(f)
	case 8:
		*(*float64)(ptr) = f
	}
	return v
}

func makeFloat32(flags valueFlags, f float32, t *RawType) Value {
	v := Value{
		typecode: t,
		flags:    flags,
	}
	*(*float32)(unsafe.Pointer(&v.value)) = float32(f)
	return v
}

func makeComplex(flags valueFlags, f complex128, t *RawType) Value {
	size := t.Size()

	v := Value{
		typecode: t,
		flags:    flags,
	}

	ptr := unsafe.Pointer(&v.value)
	if size > unsafe.Sizeof(uintptr(0)) {
		ptr = alloc(size, gclayout.NoPtrs.AsPtr())
		v.value = ptr
	}

	switch size {
	case 8:
		*(*complex64)(ptr) = complex64(f)
	case 16:
		*(*complex128)(ptr) = f
	}
	return v
}

func cvtIntString(v Value, t *RawType) Value {
	s := "\uFFFD"
	if x := v.Int(); int64(rune(x)) == x {
		s = string(rune(x))
	}
	return Value{
		typecode: t,
		value:    unsafe.Pointer(&s),
		flags:    v.flags,
	}
}

func cvtUintString(v Value, t *RawType) Value {
	s := "\uFFFD"
	if x := v.Uint(); uint64(rune(x)) == x {
		s = string(rune(x))
	}

	return Value{
		typecode: t,
		value:    unsafe.Pointer(&s),
		flags:    v.flags,
	}
}

//go:linkname stringToRunes runtime.stringToRunes
func stringToRunes(s string) []rune

func cvtStringRunes(v Value, t *RawType) Value {
	b := stringToRunes(*(*string)(v.value))
	return Value{
		typecode: t,
		value:    unsafe.Pointer(&b),
		flags:    v.flags,
	}
}

//go:linkname stringFromRunes runtime.stringFromRunes
func stringFromRunes(r []rune) string

func cvtRunesString(v Value, t *RawType) Value {
	s := stringFromRunes(*(*[]rune)(v.value))
	return Value{
		typecode: t,
		value:    unsafe.Pointer(&s),
		flags:    v.flags,
	}
}

//go:linkname slicePanic runtime.slicePanic
func slicePanic()

func MakeSlice(typ Type, len, cap int) Value {
	if typ.Kind() != Slice {
		panic("reflect.MakeSlice of non-slice type")
	}

	rtype := typ.(*RawType)

	ulen := uint(len)
	ucap := uint(cap)
	maxSize := (^uintptr(0)) / 2
	elem := rtype.elem()
	elementSize := elem.Size()
	if elementSize > 1 {
		maxSize /= uintptr(elementSize)
	}
	if ulen > ucap || ucap > uint(maxSize) {
		slicePanic()
	}

	// This can't overflow because of the above checks.
	size := uintptr(ucap) * elementSize

	var slice sliceHeader
	slice.cap = uintptr(ucap)
	slice.len = uintptr(ulen)
	layout := elem.gcLayout()

	slice.data = alloc(size, layout)

	return Value{
		typecode: rtype,
		value:    unsafe.Pointer(&slice),
		flags:    valueFlagExported,
	}
}

func SliceAt(typ Type, p unsafe.Pointer, n int) Value {
	maxSize := ^uintptr(0)
	elementSize := typ.Size()
	if elementSize > 1 {
		maxSize /= elementSize
	}
	if n < 0 || uint64(n) > uint64(maxSize) || p == nil && n != 0 {
		slicePanic()
	}
	if uintptr(n)*elementSize > -uintptr(p) {
		slicePanic()
	}

	slice := sliceHeader{
		data: p,
		len:  uintptr(n),
		cap:  uintptr(n),
	}
	return Value{
		typecode: SliceOf(typ).(*RawType),
		value:    unsafe.Pointer(&slice),
		flags:    valueFlagExported,
	}
}

var zerobuffer unsafe.Pointer

const zerobufferLen = 32

func init() {
	// 32 characters of zero bytes
	zerobufferStr := "\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00"
	zerobuffer = unsafe.Pointer(unsafe.StringData(zerobufferStr))
}

func Zero(typ Type) Value {
	size := typ.Size()
	if size <= unsafe.Sizeof(uintptr(0)) {
		return Value{
			typecode: typ.(*RawType),
			value:    nil,
			flags:    valueFlagExported,
		}
	}

	if size <= zerobufferLen {
		return Value{
			typecode: typ.(*RawType),
			value:    unsafe.Pointer(zerobuffer),
			flags:    valueFlagExported,
		}
	}

	return Value{
		typecode: typ.(*RawType),
		value:    alloc(size, typ.(*RawType).gcLayout()),
		flags:    valueFlagExported,
	}
}

// New is the reflect equivalent of the new(T) keyword, returning a pointer to a
// new value of the given type.
func New(typ Type) Value {
	return Value{
		typecode: pointerTo(typ.(*RawType)),
		value:    alloc(typ.Size(), typ.(*RawType).gcLayout()),
		flags:    valueFlagExported,
	}
}

type funcHeader struct {
	Context unsafe.Pointer
	Code    unsafe.Pointer
}

type reflectCallAdapter func(uintptr, unsafe.Pointer, *unsafe.Pointer, *unsafe.Pointer)

//go:extern internal/reflectlite.funcCallTypes
var funcCallTypes **RawType

//go:extern internal/reflectlite.funcCallAdapters
var funcCallAdapters *unsafe.Pointer

//go:extern internal/reflectlite.funcCallLinksLen
var funcCallLinksLen uintptr

//go:extern internal/reflectlite.makeFuncTypes
var makeFuncTypes **RawType

//go:extern internal/reflectlite.makeFuncAdapters
var makeFuncAdapters *unsafe.Pointer

//go:extern internal/reflectlite.makeFuncLinksLen
var makeFuncLinksLen uintptr

type makeFuncContext struct {
	typ             *RawType
	callbackContext unsafe.Pointer
	callbackCode    unsafe.Pointer
}

// Slice header that matches the underlying structure. Used for when we switch
// to a precise GC, which needs to know exactly where pointers live.
type sliceHeader struct {
	data unsafe.Pointer
	len  uintptr
	cap  uintptr
}

// Verify SliceHeader size.
// See https://github.com/tinygo-org/tinygo/pull/4156
// and https://github.com/tinygo-org/tinygo/issues/1284.
var (
	_ [unsafe.Sizeof([]byte{})]byte = [unsafe.Sizeof(sliceHeader{})]byte{}
)

type ValueError struct {
	Method string
	Kind   Kind
}

func (e *ValueError) Error() string {
	method := e.Method
	qualified := false
	for i := 0; i < len(method); i++ {
		if method[i] == '.' {
			qualified = true
			break
		}
	}
	if !qualified {
		method = "reflect.Value." + method
	}
	if e.Kind == 0 {
		return "reflect: call of " + method + " on zero Value"
	}
	return "reflect: call of " + method + " on " + e.Kind.String() + " Value"
}

//go:linkname memcpy runtime.memcpy
func memcpy(dst, src unsafe.Pointer, size uintptr)

//go:linkname memmove runtime.memmove
func memmove(dst, src unsafe.Pointer, size uintptr)

//go:linkname memzero runtime.memzero
func memzero(ptr unsafe.Pointer, size uintptr)

//go:linkname alloc runtime.alloc
func alloc(size uintptr, layout unsafe.Pointer) unsafe.Pointer

//go:linkname sliceAppend runtime.sliceAppend
func sliceAppend(srcBuf, elemsBuf unsafe.Pointer, srcLen, srcCap, elemsLen uintptr, elemSize uintptr, layout unsafe.Pointer) (unsafe.Pointer, uintptr, uintptr)

// Copy copies the contents of src into dst until either
// dst has been filled or src has been exhausted.
func Copy(dst, src Value) int {
	compatibleTypes := false ||
		// dst and src are both slices or arrays with equal types
		((dst.typecode.Kind() == Slice || dst.typecode.Kind() == Array) &&
			(src.typecode.Kind() == Slice || src.typecode.Kind() == Array) &&
			(dst.typecode.elem() == src.typecode.elem())) ||
		// dst is array or slice of uint8 and src is string
		((dst.typecode.Kind() == Slice || dst.typecode.Kind() == Array) &&
			dst.typecode.elem().Kind() == Uint8 &&
			src.typecode.Kind() == String)

	if !compatibleTypes {
		panic("Copy: type mismatch: " + dst.typecode.String() + "/" + src.typecode.String())
	}

	// Can read from an unaddressable array but not write to one.
	if dst.typecode.Kind() == Array && !dst.isIndirect() {
		panic("reflect.Copy: unaddressable array value")
	}

	dstbuf, dstlen := buflen(dst)
	srcbuf, srclen := buflen(src)

	if srclen > 0 {
		dst.checkRO()
	}

	minLen := min(dstlen, srclen)
	elemSize := dst.typecode.elem().Size()
	memmove(dstbuf, srcbuf, minLen*elemSize)
	return int(minLen)
}

func buflen(v Value) (unsafe.Pointer, uintptr) {
	var buf unsafe.Pointer
	var length uintptr
	switch v.typecode.Kind() {
	case Slice:
		hdr := (*sliceHeader)(v.value)
		buf = hdr.data
		length = hdr.len
	case Array:
		if v.isIndirect() || v.typecode.Size() > unsafe.Sizeof(uintptr(0)) {
			buf = v.value
		} else {
			buf = unsafe.Pointer(&v.value)
		}
		length = uintptr(v.Len())
	case String:
		s := *(*string)(v.value)
		buf = unsafe.Pointer(unsafe.StringData(s))
		length = uintptr(len(s))
	default:
		// This shouldn't happen
		panic("reflect.Copy: not slice or array or string")
	}

	return buf, length
}

//go:linkname sliceGrow runtime.sliceGrow
func sliceGrow(buf unsafe.Pointer, oldLen, oldCap, newCap, elemSize uintptr, layout unsafe.Pointer) (unsafe.Pointer, uintptr, uintptr)

// extend slice to hold n new elements
func extendSlice(v Value, n int) sliceHeader {
	if v.Kind() != Slice {
		panic(&ValueError{Method: "extendSlice", Kind: v.Kind()})
	}

	var old sliceHeader
	if v.value != nil {
		old = *(*sliceHeader)(v.value)
	}

	elem := v.typecode.elem()
	elemSize := elem.Size()
	elemLayout := elem.gcLayout()
	nbuf, nlen, ncap := sliceGrow(old.data, old.len, old.cap, old.len+uintptr(n), elemSize, elemLayout)

	return sliceHeader{
		data: nbuf,
		len:  nlen + uintptr(n),
		cap:  ncap,
	}
}

// Append appends the values x to a slice s and returns the resulting slice.
// As in Go, each x's value must be assignable to the slice's element type.
func Append(v Value, x ...Value) Value {
	if v.Kind() != Slice {
		panic(&ValueError{Method: "Append", Kind: v.Kind()})
	}
	if v.isRO() {
		panic("reflect.Append using value obtained using unexported field")
	}
	oldLen := v.Len()
	newslice := extendSlice(v, len(x))
	v.flags = valueFlagExported
	v.value = (unsafe.Pointer)(&newslice)
	for i, xx := range x {
		v.Index(oldLen + i).Set(xx)
	}
	return v
}

// AppendSlice appends a slice t to a slice s and returns the resulting slice.
// The slices s and t must have the same element type.
func AppendSlice(s, t Value) Value {
	if s.typecode.Kind() != Slice || t.typecode.Kind() != Slice || s.typecode != t.typecode {
		// Not a very helpful error message, but shortened to just one error to
		// keep code size down.
		panic("reflect.AppendSlice: invalid types")
	}
	if !s.isExported() || !t.isExported() {
		panic("reflect.AppendSlice using value obtained using unexported field")
	}
	sSlice := (*sliceHeader)(s.value)
	tSlice := (*sliceHeader)(t.value)
	elem := s.typecode.elem()
	elemSize := elem.Size()
	elemLayout := elem.gcLayout()
	ptr, len, cap := sliceAppend(sSlice.data, tSlice.data, sSlice.len, sSlice.cap, tSlice.len, elemSize, elemLayout)
	result := &sliceHeader{
		data: ptr,
		len:  len,
		cap:  cap,
	}
	return Value{
		typecode: s.typecode,
		value:    unsafe.Pointer(result),
		flags:    valueFlagExported,
	}
}

// Grow increases the slice's capacity, if necessary, to guarantee space for
// another n elements. After Grow(n), at least n elements can be appended
// to the slice without another allocation.
//
// It panics if v's Kind is not a Slice or if n is negative or too large to
// allocate the memory.
func (v Value) Grow(n int) {
	if !v.isIndirect() {
		panic("reflect.Value.Grow using unaddressable value")
	}
	v.checkRO()
	if v.Kind() != Slice {
		panic(&ValueError{Method: "Grow", Kind: v.Kind()})
	}
	if n < 0 {
		panic("reflect.Value.Grow: negative len")
	}
	slice := (*sliceHeader)(v.value)
	newslice := extendSlice(v, n)
	// Only copy the new data and cap: the len remains unchanged.
	slice.data = newslice.data
	slice.cap = newslice.cap
}

//go:linkname hashmapStringSet runtime.hashmapStringSet
func hashmapStringSet(m unsafe.Pointer, key string, value unsafe.Pointer)

//go:linkname hashmapBinarySet runtime.hashmapBinarySet
func hashmapBinarySet(m unsafe.Pointer, key, value unsafe.Pointer)

//go:linkname hashmapGenericSet runtime.hashmapGenericSet
func hashmapGenericSet(m unsafe.Pointer, key, value unsafe.Pointer)

//go:linkname hashmapStringDelete runtime.hashmapStringDelete
func hashmapStringDelete(m unsafe.Pointer, key string)

//go:linkname hashmapBinaryDelete runtime.hashmapBinaryDelete
func hashmapBinaryDelete(m unsafe.Pointer, key unsafe.Pointer)

//go:linkname hashmapGenericDelete runtime.hashmapGenericDelete
func hashmapGenericDelete(m unsafe.Pointer, key unsafe.Pointer)

func (v Value) SetMapIndex(key, elem Value) {
	v.checkRO()
	if v.Kind() != Map {
		panic(&ValueError{Method: "SetMapIndex", Kind: v.Kind()})
	}

	vkey := v.typecode.key()

	// compare key type with actual key type of map
	if !key.typecode.AssignableTo(vkey) {
		panic("reflect.Value.SetMapIndex: value of type " + key.typecode.String() + " is not assignable to type " + vkey.String())
	}

	// if elem is the zero Value, it means delete
	del := elem == Value{}

	if !del && !elem.typecode.AssignableTo(v.typecode.elem()) {
		panic("reflect.Value.SetMapIndex: value of type " + elem.typecode.String() + " is not assignable to type " + v.typecode.elem().String())
	}

	// make elem an interface if it needs to be converted
	if !del && v.typecode.elem().Kind() == Interface && elem.typecode.Kind() != Interface {
		val := elem.value
		if elem.isIndirect() && elem.typecode.Size() <= unsafe.Sizeof(uintptr(0)) {
			val = loadInlineValue(elem.value, elem.typecode)
		}
		intf := composeInterface(unsafe.Pointer(elem.typecode), val)
		elem = Value{
			typecode: v.typecode.elem(),
			value:    unsafe.Pointer(&intf),
		}
	}

	if vkey.Kind() == String {
		if del {
			hashmapStringDelete(v.pointer(), *(*string)(key.value))
		} else {
			var elemptr unsafe.Pointer
			if elem.isIndirect() || elem.typecode.Size() > unsafe.Sizeof(uintptr(0)) {
				elemptr = elem.value
			} else {
				elemptr = unsafe.Pointer(&elem.value)
			}
			hashmapStringSet(v.pointer(), *(*string)(key.value), elemptr)
		}

	} else if vkey.isBinary() {
		var keyptr unsafe.Pointer
		if key.isIndirect() || key.typecode.Size() > unsafe.Sizeof(uintptr(0)) {
			keyptr = key.value
		} else {
			keyptr = unsafe.Pointer(&key.value)
		}

		if del {
			hashmapBinaryDelete(v.pointer(), keyptr)
		} else {
			var elemptr unsafe.Pointer
			if elem.isIndirect() || elem.typecode.Size() > unsafe.Sizeof(uintptr(0)) {
				elemptr = elem.value
			} else {
				elemptr = unsafe.Pointer(&elem.value)
			}
			hashmapBinarySet(v.pointer(), keyptr, elemptr)
		}
	} else {
		// Compiler-generated hash/equal path.
		keyptr := genericKeyPtr(vkey, key)

		if del {
			hashmapGenericDelete(v.pointer(), keyptr)
		} else {
			var elemptr unsafe.Pointer
			if elem.isIndirect() || elem.typecode.Size() > unsafe.Sizeof(uintptr(0)) {
				elemptr = elem.value
			} else {
				elemptr = unsafe.Pointer(&elem.value)
			}

			hashmapGenericSet(v.pointer(), keyptr, elemptr)
		}
	}
}

// FieldByIndex returns the nested field corresponding to index.
func (v Value) FieldByIndex(index []int) Value {
	if len(index) == 1 {
		return v.Field(index[0])
	}
	if v.Kind() != Struct {
		panic(&ValueError{"FieldByIndex", v.Kind()})
	}
	for i, x := range index {
		if i > 0 {
			if v.Kind() == Pointer && v.typecode.elem().Kind() == Struct {
				if v.IsNil() {
					panic("reflect: indirection through nil pointer to embedded struct")
				}
				v = v.Elem()
			}
		}
		v = v.Field(x)
	}
	return v
}

// FieldByIndexErr returns the nested field corresponding to index.
func (v Value) FieldByIndexErr(index []int) (Value, error) {
	if len(index) == 1 {
		return v.Field(index[0]), nil
	}
	if v.Kind() != Struct {
		panic(&ValueError{"FieldByIndexErr", v.Kind()})
	}
	for i, x := range index {
		if i > 0 && v.Kind() == Pointer && v.typecode.elem().Kind() == Struct {
			if v.IsNil() {
				return Value{}, fieldByIndexError("reflect: indirection through nil pointer to embedded struct field " + v.typecode.elem().Name())
			}
			v = v.Elem()
		}
		v = v.Field(x)
	}
	return v, nil
}

type fieldByIndexError string

func (e fieldByIndexError) Error() string {
	return string(e)
}

func (v Value) FieldByName(name string) Value {
	if v.Kind() != Struct {
		panic(&ValueError{"FieldByName", v.Kind()})
	}

	if field, ok := v.typecode.FieldByName(name); ok {
		return v.FieldByIndex(field.Index)
	}
	return Value{}
}

func (v Value) FieldByNameFunc(match func(string) bool) Value {
	if v.Kind() != Struct {
		panic(&ValueError{"FieldByName", v.Kind()})
	}

	if field, ok := v.typecode.FieldByNameFunc(match); ok {
		return v.FieldByIndex(field.Index)
	}
	return Value{}
}

//go:linkname hashmapMake runtime.hashmapMake
func hashmapMake(keySize, valueSize uintptr, sizeHint uintptr, typeInfo unsafe.Pointer, alg uint8) unsafe.Pointer

//go:linkname hashmapMakeReflect runtime.hashmapMakeReflect
func hashmapMakeReflect(keySize, valueSize, sizeHint uintptr, typeInfo, keyType unsafe.Pointer) unsafe.Pointer

//go:linkname chanMake runtime.chanMake
func chanMake(elementSize uintptr, bufSize uintptr, elementLayout unsafe.Pointer) unsafe.Pointer

type channelOp struct {
	next  unsafe.Pointer
	task  unsafe.Pointer
	index uint32
	value unsafe.Pointer
}

type chanSelectState struct {
	ch      unsafe.Pointer
	value   unsafe.Pointer
	recvbuf unsafe.Pointer
}

//go:linkname chanSend runtime.chanSend
func chanSend(ch, value unsafe.Pointer, op *channelOp)

//go:linkname chanRecv runtime.chanRecv
func chanRecv(ch, value unsafe.Pointer, op *channelOp) bool

//go:linkname chanTrySend runtime.chanTrySend
func chanTrySend(ch, value unsafe.Pointer) bool

//go:linkname chanTryRecv runtime.chanTryRecv
func chanTryRecv(ch, value unsafe.Pointer) (received, ok bool)

//go:linkname chanClose runtime.chanClose
func chanClose(ch unsafe.Pointer)

//go:linkname chanSelect runtime.chanSelect
func chanSelect(recvbuf unsafe.Pointer, states []chanSelectState, ops []channelOp) (uint32, bool)

// MakeMapWithSize creates a new map with the specified type and initial space
// for approximately n elements.
func MakeMapWithSize(typ Type, n int) Value {
	if typ.Kind() != Map {
		panic(&ValueError{Method: "MakeMap", Kind: typ.Kind()})
	}

	if n < 0 {
		panic("reflect.MakeMapWithSize: negative size hint")
	}

	key := typ.Key().(*RawType)
	val := typ.Elem().(*RawType)
	typeInfo := typ.(*RawType).hashmapTypeInfo()

	var m unsafe.Pointer

	if key.Kind() == String {
		m = hashmapMake(key.Size(), val.Size(), uintptr(n), typeInfo, uint8(tinygo.HashmapAlgorithmString))
	} else if key.isBinary() {
		m = hashmapMake(key.Size(), val.Size(), uintptr(n), typeInfo, uint8(tinygo.HashmapAlgorithmBinary))
	} else {
		// Composite key type (struct with strings, floats, etc.).
		// Use runtime-generated hash/equal closures that walk the
		// type structure, matching the compiler-generated functions.
		m = hashmapMakeReflect(key.Size(), val.Size(), uintptr(n), typeInfo, unsafe.Pointer(key))
	}

	return Value{
		typecode: typ.(*RawType),
		value:    m,
		flags:    valueFlagExported,
	}
}

// MakeMap creates a new map with the specified type.
func MakeMap(typ Type) Value {
	return MakeMapWithSize(typ, 8)
}

// MakeChan creates a new channel with the specified type and buffer size.
func MakeChan(typ Type, size int) Value {
	if typ.Kind() != Chan {
		panic(&ValueError{Method: "MakeChan", Kind: typ.Kind()})
	}
	if size < 0 {
		panic("reflect.MakeChan: negative buffer size")
	}
	if typ.(*RawType).ChanDir() != BothDir {
		panic("reflect.MakeChan: unidirectional channel type")
	}
	elem := typ.Elem().(*RawType)
	ch := chanMake(elem.Size(), uintptr(size), elem.gcLayout())
	return Value{
		typecode: typ.(*RawType),
		value:    ch,
		flags:    valueFlagExported,
	}
}

func (v Value) Call(in []Value) []Value {
	return v.call(in, false)
}

func (v Value) CallSlice(in []Value) []Value {
	return v.call(in, true)
}

func (v Value) call(in []Value, callSlice bool) []Value {
	method := "Call"
	if callSlice {
		method = "CallSlice"
	}
	if v.Kind() != Func {
		panic(&ValueError{Method: method, Kind: v.Kind()})
	}
	if !v.isExported() || v.isRO() {
		panic("reflect: " + method + " using value obtained using unexported field")
	}
	fn := (*funcHeader)(v.value)
	if fn.Code == nil {
		panic("reflect: call of nil function")
	}

	typ := v.typecode
	numIn := typ.NumIn()
	var args []Value
	if callSlice {
		if !typ.IsVariadic() {
			panic("reflect: CallSlice of non-variadic function")
		}
		if len(in) != numIn {
			panic("reflect: CallSlice with wrong argument count")
		}
		args = in
	} else if typ.IsVariadic() {
		fixed := numIn - 1
		if len(in) < fixed {
			panic("reflect: Call with too few input arguments")
		}
		args = make([]Value, numIn)
		copy(args, in[:fixed])
		sliceType := typ.In(fixed).(*RawType)
		variadic := MakeSlice(sliceType, len(in)-fixed, len(in)-fixed)
		elemType := sliceType.elem()
		for i, arg := range in[fixed:] {
			checkCallArgument(arg, elemType)
			variadic.Index(i).Set(arg)
		}
		args[fixed] = variadic
	} else {
		if len(in) != numIn {
			panic("reflect: Call with wrong argument count")
		}
		args = in
	}

	argPointers := make([]unsafe.Pointer, numIn)
	for i, arg := range args {
		paramType := typ.In(i).(*RawType)
		checkCallArgument(arg, paramType)
		storage := New(paramType).Elem()
		storage.Set(arg)
		argPointers[i] = storage.value
	}

	numOut := typ.NumOut()
	resultStorage := make([]Value, numOut)
	resultPointers := make([]unsafe.Pointer, numOut)
	for i := range numOut {
		result := &resultStorage[i]
		result.typecode = typ.Out(i).(*RawType)
		result.flags = valueFlagExported
		size := result.typecode.Size()
		if size <= unsafe.Sizeof(uintptr(0)) {
			resultPointers[i] = result.inlineValuePointer()
		} else {
			result.value = alloc(size, result.typecode.gcLayout())
			resultPointers[i] = result.value
		}
	}

	if fn.Code == makeFuncStubCode() || fn.Code == makeFuncAdapterFor(typ) {
		callMakeFunc(fn.Context, argPointers, resultPointers, false)
	} else {
		adapter := reflectCallAdapterFor(typ)
		call := *(*reflectCallAdapter)(unsafe.Pointer(&funcHeader{Code: adapter}))
		call(uintptr(fn.Code), fn.Context, unsafe.SliceData(argPointers), unsafe.SliceData(resultPointers))
	}
	runtimeKeepAlive(v.typecode)
	runtimeKeepAlive(v.value)
	runtimeKeepAlive(unsafe.SliceData(argPointers))
	return resultStorage
}

func checkCallArgument(arg Value, typ *RawType) {
	if !arg.IsValid() {
		panic("reflect: Call using zero Value argument")
	}
	if !arg.isExported() || arg.isRO() {
		panic("reflect: Call using value obtained using unexported field")
	}
	if !arg.typecode.AssignableTo(typ) {
		panic("reflect: Call using " + arg.typecode.String() + " as type " + typ.String())
	}
}

func reflectCallAdapterFor(typ *RawType) unsafe.Pointer {
	typ = typ.underlying()
	types := unsafe.Slice(funcCallTypes, funcCallLinksLen)
	adapters := unsafe.Slice(funcCallAdapters, funcCallLinksLen)
	for i, candidate := range types {
		if candidate == typ {
			return adapters[i]
		}
	}
	panic("reflect: function type has no call adapter")
}

func MakeFunc(typ Type, callbackContext, callbackCode unsafe.Pointer) Value {
	if typ.Kind() != Func {
		panic("reflect: call of MakeFunc with non-Func type")
	}
	rawType := typ.(*RawType)
	context := &makeFuncContext{
		typ:             rawType,
		callbackContext: callbackContext,
		callbackCode:    callbackCode,
	}
	header := &funcHeader{
		Context: unsafe.Pointer(context),
		Code:    makeFuncAdapterFor(rawType),
	}
	return Value{
		typecode: rawType,
		value:    unsafe.Pointer(header),
		flags:    valueFlagExported,
	}
}

func makeFuncAdapterFor(typ *RawType) unsafe.Pointer {
	typ = typ.underlying()
	types := unsafe.Slice(makeFuncTypes, makeFuncLinksLen)
	adapters := unsafe.Slice(makeFuncAdapters, makeFuncLinksLen)
	for i, candidate := range types {
		if candidate == typ {
			return adapters[i]
		}
	}
	return makeFuncStubCode()
}

func makeFuncStub() {
	panic("reflect: internal error: called MakeFunc stub")
}

func makeFuncStubCode() unsafe.Pointer {
	stub := makeFuncStub
	return (*funcHeader)(unsafe.Pointer(&stub)).Code
}

//go:noinline
func makeFuncCall(context unsafe.Pointer, argPointers, resultPointers *unsafe.Pointer) {
	typ := (*makeFuncContext)(context).typ
	callMakeFunc(context, unsafe.Slice(argPointers, typ.NumIn()), unsafe.Slice(resultPointers, typ.NumOut()), true)
}

func callMakeFunc(context unsafe.Pointer, argPointers, resultPointers []unsafe.Pointer, copyArgs bool) {
	impl := (*makeFuncContext)(context)
	args := make([]Value, len(argPointers))
	for i, ptr := range argPointers {
		typ := impl.typ.In(i).(*RawType)
		size := typ.Size()
		value := ptr
		if size <= unsafe.Sizeof(uintptr(0)) {
			value = loadInlineValue(ptr, typ)
		} else if copyArgs {
			value = alloc(size, typ.gcLayout())
			memcpy(value, ptr, size)
		}
		args[i] = Value{
			typecode: typ,
			value:    value,
			flags:    valueFlagExported,
		}
	}

	callbackHeader := funcHeader{
		Context: impl.callbackContext,
		Code:    impl.callbackCode,
	}
	callback := *(*func([]Value) []Value)(unsafe.Pointer(&callbackHeader))
	out := callback(args)
	if len(out) != len(resultPointers) {
		panic("reflect: wrong return count from function created by MakeFunc")
	}
	for i, result := range out {
		typ := impl.typ.Out(i).(*RawType)
		if !result.IsValid() {
			panic("reflect: function created by MakeFunc returned zero Value")
		}
		if !result.isExported() || result.isRO() {
			panic("reflect: function created by MakeFunc returned value obtained from unexported field")
		}
		if !result.typecode.AssignableTo(typ) {
			panic("reflect.MakeFunc: value of type " + result.typecode.String() + " is not assignable to type " + typ.String())
		}
		storage := Value{
			typecode: typ,
			value:    resultPointers[i],
			flags:    valueFlagIndirect | valueFlagExported,
		}
		storage.Set(result)
	}
	runtimeKeepAlive(impl)
	runtimeKeepAlive(unsafe.SliceData(out))
}

//go:linkname dynamicMethodContext internal/reflectlite.dynamicMethodContext
func dynamicMethodContext(actualType, receiver, signature unsafe.Pointer) unsafe.Pointer {
	typ := (*RawType)(actualType)
	for _, method := range typ.dynamicMethods() {
		if method.source.signature != signature {
			continue
		}
		receiverValue := Value{
			typecode: typ,
			value:    receiver,
			flags:    valueFlagExported,
		}
		callback := func(args []Value) []Value { return method.call(receiverValue, args) }
		header := (*funcHeader)(unsafe.Pointer(&callback))
		return unsafe.Pointer(&makeFuncContext{
			typ:             method.funcType(nil),
			callbackContext: header.Context,
			callbackCode:    header.Code,
		})
	}
	panic("reflect: dynamic method is unavailable")
}

//go:linkname dynamicTypeHasMethod internal/reflectlite.dynamicTypeHasMethod
func dynamicTypeHasMethod(actualType, signature unsafe.Pointer) bool {
	if actualType == nil {
		return false
	}
	for _, method := range (*RawType)(actualType).dynamicMethods() {
		if method.source.signature == signature {
			return true
		}
	}
	return false
}

func (v Value) Method(i int) Value {
	if !v.IsValid() {
		panic(&ValueError{Method: "Method", Kind: Invalid})
	}
	if i < 0 || i >= v.NumMethod() {
		panic("reflect: Method index out of range")
	}
	method := v.typecode.Method(i)
	isInterface := v.Kind() == Interface
	boundType := method.Type
	if isInterface {
		if v.IsNil() {
			panic("reflect: Method on nil interface value")
		}
	} else {
		if !method.Func.IsValid() {
			panic("reflect: method function is unavailable")
		}
		ft := method.Type.funcDescriptor()
		numIn, numOut := int(ft.numIn), int(ft.numOut&^funcTypeVariadic)
		inOut := unsafe.Slice((**RawType)(unsafe.Pointer(&ft.inOut)), numIn+numOut)
		boundType = funcOf(inOut[1:numIn], inOut[numIn:], ft.numOut&funcTypeVariadic != 0)
	}
	callback := func(args []Value) []Value {
		receiver, fn := v, method.Func
		if isInterface {
			receiver = v.Elem()
			if !receiver.IsValid() {
				panic("reflect: call of method on nil interface value")
			}
			concrete, ok := receiver.typecode.MethodByName(method.Name)
			if !ok || !concrete.Func.IsValid() {
				panic("reflect: method function is unavailable")
			}
			fn = concrete.Func
		}
		callArgs := make([]Value, len(args)+1)
		callArgs[0] = receiver
		copy(callArgs[1:], args)
		if method.Type.IsVariadic() {
			return fn.CallSlice(callArgs)
		}
		return fn.Call(callArgs)
	}
	callbackHeader := (*funcHeader)(unsafe.Pointer(&callback))
	result := MakeFunc(boundType, callbackHeader.Context, callbackHeader.Code)
	result.flags = v.flags & (valueFlagExported | valueFlagRO)
	if method.PkgPath != "" {
		result.flags &^= valueFlagExported
	}
	return result
}

func (v Value) MethodByName(name string) Value {
	if !v.IsValid() {
		panic(&ValueError{Method: "MethodByName", Kind: Invalid})
	}
	method, ok := v.typecode.MethodByName(name)
	if !ok {
		return Value{}
	}
	return v.Method(method.Index)
}

func (v Value) Send(x Value) {
	v.send(x, false, "reflect.Value.Send")
}

func (v Value) TrySend(x Value) bool {
	return v.send(x, true, "reflect.Value.TrySend")
}

func (v Value) send(x Value, nonBlocking bool, method string) bool {
	v.sendCheck(x, method)
	var iface interface{}
	value := chanSendValue(&x, v.typecode.elem(), &iface)
	if chanTrySend(v.pointer(), value) {
		return true
	}
	if nonBlocking {
		return false
	}
	v.sendBlocking(x)
	return true
}

// The channel queue keeps pointers to these locals, so they are heap allocated.
// Not inlining keeps that allocation out of the fast path in send.
//
//go:noinline
func (v Value) sendBlocking(x Value) {
	var iface interface{}
	value := chanSendValue(&x, v.typecode.elem(), &iface)
	var op channelOp
	chanSend(v.pointer(), value, &op)
}

func (v Value) Recv() (x Value, ok bool) {
	return v.recv(false, "reflect.Value.Recv")
}

func (v Value) TryRecv() (x Value, ok bool) {
	return v.recv(true, "reflect.Value.TryRecv")
}

func (v Value) recv(nonBlocking bool, method string) (Value, bool) {
	v.recvCheck(method)
	value := New(v.typecode.elem()).Elem()
	received, ok := chanTryRecv(v.pointer(), value.value)
	if received {
		return chanRecvValue(value), ok
	}
	if nonBlocking {
		return Value{}, false
	}
	return v.recvBlocking(value)
}

// The channel queue keeps a pointer to op, so it is heap allocated.
// Not inlining keeps that allocation out of the fast path in recv.
//
//go:noinline
func (v Value) recvBlocking(value Value) (Value, bool) {
	var op channelOp
	ok := chanRecv(v.pointer(), value.value, &op)
	return chanRecvValue(value), ok
}

func (v Value) Close() {
	if v.Kind() != Chan {
		panic(&ValueError{Method: "reflect.Value.Close", Kind: v.Kind()})
	}
	if !v.isExported() {
		panic("reflect: cannot use value obtained using unexported field as channel")
	}
	if v.typecode.ChanDir()&SendDir == 0 {
		panic("reflect: close of receive-only channel")
	}
	chanClose(v.pointer())
}

type SelectDir int

const (
	SelectSend SelectDir = iota + 1
	SelectRecv
	SelectDefault
)

type SelectCase struct {
	Dir  SelectDir
	Chan Value
	Send Value
}

func Select(cases []SelectCase) (chosen int, recv Value, recvOK bool) {
	if len(cases) > 65536 {
		panic("reflect.Select: too many cases (max 65536)")
	}

	states := make([]chanSelectState, len(cases))
	defaultIndex := -1
	for i, c := range cases {
		switch c.Dir {
		default:
			panic("reflect.Select: invalid Dir")
		case SelectDefault:
			if defaultIndex >= 0 {
				panic("reflect.Select: multiple default cases")
			}
			if c.Chan.IsValid() {
				panic("reflect.Select: default case has Chan value")
			}
			if c.Send.IsValid() {
				panic("reflect.Select: default case has Send value")
			}
			defaultIndex = i
		case SelectSend:
			if !c.Chan.IsValid() {
				continue
			}
			if !c.Send.IsValid() {
				panic("reflect.Select: SendDir case missing Send value")
			}
			c.Chan.sendCheck(c.Send, "reflect.Select")
			states[i].ch = c.Chan.pointer()
			send := c.Send
			var iface interface{}
			states[i].value = chanSendValue(&send, c.Chan.typecode.elem(), &iface)
		case SelectRecv:
			if c.Send.IsValid() {
				panic("reflect.Select: RecvDir case has Send value")
			}
			if !c.Chan.IsValid() {
				continue
			}
			c.Chan.recvCheck("reflect.Select")
			states[i].ch = c.Chan.pointer()
			elem := c.Chan.typecode.elem()
			states[i].recvbuf = alloc(elem.Size(), elem.gcLayout())
		}
	}

	if len(cases) == 0 {
		var op channelOp
		chanRecv(nil, nil, &op)
	}

	var ops []channelOp
	if defaultIndex < 0 {
		ops = make([]channelOp, len(states))
	}
	index, ok := chanSelect(nil, states, ops)
	if index == ^uint32(0) {
		return defaultIndex, Value{}, false
	}
	chosen = int(index)
	if cases[chosen].Dir == SelectRecv {
		value := Value{
			typecode: cases[chosen].Chan.typecode.elem(),
			value:    states[chosen].recvbuf,
		}
		return chosen, chanRecvValue(value), ok
	}
	return chosen, Value{}, false
}

func (v Value) sendCheck(x Value, method string) {
	if v.Kind() != Chan {
		panic(&ValueError{Method: method, Kind: v.Kind()})
	}
	if !v.isExported() {
		panic("reflect: cannot use value obtained using unexported field as channel")
	}
	if v.typecode.ChanDir()&SendDir == 0 {
		if method == "reflect.Select" {
			panic("reflect.Select: SendDir case using recv-only channel")
		}
		panic("reflect: send on recv-only channel")
	}
	if !x.IsValid() {
		panic(&ValueError{Method: method, Kind: Invalid})
	}
	if !x.isExported() {
		panic("reflect: cannot use value obtained using unexported field as value in Send")
	}
	if !x.typecode.AssignableTo(v.typecode.elem()) {
		context := "reflect.Value.Send"
		if method == "reflect.Select" {
			context = method
		}
		panic(context + ": value of type " + x.typecode.String() + " is not assignable to type " + v.typecode.elem().String())
	}
}

func (v Value) recvCheck(method string) {
	if v.Kind() != Chan {
		panic(&ValueError{Method: method, Kind: v.Kind()})
	}
	if !v.isExported() {
		panic("reflect: cannot use value obtained using unexported field as channel")
	}
	if v.typecode.ChanDir()&RecvDir == 0 {
		panic("reflect: recv on send-only channel")
	}
}

func chanRecvValue(value Value) Value {
	value.flags = valueFlagExported
	if value.typecode.Size() <= unsafe.Sizeof(uintptr(0)) {
		value.value = loadInlineValue(value.value, value.typecode)
	}
	return value
}

func loadInlineValue(ptr unsafe.Pointer, typ *RawType) unsafe.Pointer {
	size := typ.Size()
	if isBigEndian && typ.Kind() >= Bool && typ.Kind() <= Uintptr {
		return unsafe.Pointer(loadValue(ptr, size))
	}
	var value unsafe.Pointer
	memcpy(unsafe.Pointer(&value), ptr, size)
	return value
}

func (v *Value) inlineValuePointer() unsafe.Pointer {
	ptr := unsafe.Pointer(&v.value)
	if isBigEndian && v.Kind() >= Bool && v.Kind() <= Uintptr {
		return unsafe.Add(ptr, unsafe.Sizeof(v.value)-v.typecode.Size())
	}
	return ptr
}

func chanSendValue(x *Value, elem *RawType, iface *interface{}) unsafe.Pointer {
	if elem.Kind() == Interface && x.Kind() != Interface {
		value := x.value
		if x.isIndirect() && x.typecode.Size() <= unsafe.Sizeof(uintptr(0)) {
			value = chanRecvValue(*x).value
		}
		*iface = composeInterface(unsafe.Pointer(x.typecode), value)
		return unsafe.Pointer(iface)
	}
	if x.isIndirect() || x.typecode.Size() > unsafe.Sizeof(uintptr(0)) {
		return x.value
	}
	return x.inlineValuePointer()
}

func NewAt(typ Type, p unsafe.Pointer) Value {
	return Value{
		typecode: pointerTo(typ.(*RawType)),
		value:    p,
		flags:    valueFlagExported,
	}
}

// StringValue returns the string held in v, which must have kind String.
func StringValue(v Value) string {
	return *(*string)(v.value)
}
