package reflectlite

import "unsafe"

//go:linkname interfaceEqual runtime.interfaceEqual
func interfaceEqual(x, y any) bool {
	xt, xv := decomposeInterface(x)
	yt, yv := decomposeInterface(y)
	if xt != yt {
		return false
	}
	t := (*RawType)(xt)
	if t == nil {
		return true
	}
	if !t.Comparable() {
		panicUncomparable()
	}
	if t.Size() <= unsafe.Sizeof(unsafe.Pointer(nil)) {
		xv = unsafe.Pointer(new(xv))
		yv = unsafe.Pointer(new(yv))
	}
	return t.equal(xv, yv)
}

func (t *RawType) hashmapEqualSlow(x, y unsafe.Pointer, n uintptr) bool {
	return t.equal(x, y)
}

func (t *RawType) equal(x, y unsafe.Pointer) bool {
	if t.isBinary() {
		return memEqualBytes(x, y, t.Size())
	}
	switch t.Kind() {
	case Float32:
		return memEqualFloat32(x, y, 4)
	case Float64:
		return memEqualFloat64(x, y, 8)
	case Complex64:
		return *(*complex64)(x) == *(*complex64)(y)
	case Complex128:
		return *(*complex128)(x) == *(*complex128)(y)
	case String:
		return memEqualString(x, y, unsafe.Sizeof(""))
	case Array:
		len := t.Len()
		if len > 0 {
			elem := t.elem()
			elemSize := elem.Size()
			for {
				if !elem.equal(x, y) {
					return false
				}
				len--
				if len == 0 {
					break
				}
				x = unsafe.Add(x, elemSize)
				y = unsafe.Add(y, elemSize)
			}
		}
		return true
	case Struct:
		st := (*structType)(unsafe.Pointer(t.underlying()))
		for i := range st.numField {
			field := structFieldAt(st, int(i))
			_, name, offset := field.decode()
			if name == "_" {
				continue
			}
			if !field.fieldType.equal(unsafe.Add(x, offset), unsafe.Add(y, offset)) {
				return false
			}
		}
		return true
	case Interface:
		return memEqualInterface(x, y, unsafe.Sizeof(any(nil)))
	}
	panicUncomparable()
	return false
}

func (t *RawType) reflectEqual(x, y unsafe.Pointer) bool {
	if t.isBinary() {
		return memEqualBytes(x, y, t.Size())
	}
	switch t.Kind() {
	case Float32:
		return memEqualFloat32(x, y, 4)
	case Float64:
		return memEqualFloat64(x, y, 8)
	case Complex64:
		return *(*complex64)(x) == *(*complex64)(y)
	case Complex128:
		return *(*complex128)(x) == *(*complex128)(y)
	case String:
		return memEqualString(x, y, unsafe.Sizeof(""))
	case Array:
		len := t.Len()
		if len > 0 {
			elem := t.elem()
			elemSize := elem.Size()
			for {
				if !elem.reflectEqual(x, y) {
					return false
				}
				len--
				if len == 0 {
					break
				}
				x = unsafe.Add(x, elemSize)
				y = unsafe.Add(y, elemSize)
			}
		}
		return true
	case Struct:
		st := (*structType)(unsafe.Pointer(t.underlying()))
		for i := range st.numField {
			field := structFieldAt(st, int(i))
			_, name, offset := field.decode()
			if name == "_" {
				continue
			}
			if !field.fieldType.reflectEqual(unsafe.Add(x, offset), unsafe.Add(y, offset)) {
				return false
			}
		}
		return true
	case Interface:
		xt, xv := decomposeInterface(*(*any)(x))
		yt, yv := decomposeInterface(*(*any)(y))
		if xt != yt {
			return false
		}
		t := (*RawType)(xt)
		if t == nil {
			return true
		}
		if !t.Comparable() {
			reflectPanicUncomparable(t)
		}
		if t.Size() <= unsafe.Sizeof(unsafe.Pointer(nil)) {
			xv = unsafe.Pointer(new(xv))
			yv = unsafe.Pointer(new(yv))
		}
		return t.reflectEqual(xv, yv)
	}
	reflectPanicUncomparable(t)
	return false
}

func reflectPanicUncomparable(t *RawType) {
	panic("reflect.Value.Equal: values of type " + t.String() + " are not comparable")
}

//go:linkname panicUncomparable runtime.panicUncomparable
func panicUncomparable()

//go:linkname memEqualBytes runtime.memEqualBytes
func memEqualBytes(x, y unsafe.Pointer, size uintptr) bool

//go:linkname memEqualFloat32 runtime.memEqualFloat32
func memEqualFloat32(x, y unsafe.Pointer, size uintptr) bool

//go:linkname memEqualFloat64 runtime.memEqualFloat64
func memEqualFloat64(x, y unsafe.Pointer, size uintptr) bool

//go:linkname memEqualString runtime.memEqualString
func memEqualString(x, y unsafe.Pointer, size uintptr) bool

//go:linkname memEqualInterface runtime.memEqualInterface
func memEqualInterface(x, y unsafe.Pointer, size uintptr) bool

//go:linkname hashInterface runtime.hashInterface
func hashInterface(state hashState, ptr unsafe.Pointer, size uintptr) hashState {
	typecode, value := decomposeInterface(*(*any)(ptr))
	t := (*RawType)(typecode)
	if t == nil {
		// nil interface
		return 0
	}
	if !t.Comparable() {
		panicUncomparable()
	}
	state = hashUintptr(state, uintptr(unsafe.Pointer(t)))
	if t.Size() <= unsafe.Sizeof(unsafe.Pointer(nil)) {
		value = unsafe.Pointer(new(value))
	}
	return t.hash(state, value)
}

func (t *RawType) hashmapHashSlow(state hashState, ptr unsafe.Pointer, size uintptr) hashState {
	return t.hash(state, ptr)
}

func (t *RawType) hash(state hashState, ptr unsafe.Pointer) hashState {
	if t.isBinary() {
		return hashBytes(state, ptr, t.Size())
	}
	switch t.Kind() {
	case Float32:
		return hashFloat32(state, ptr, 4)
	case Float64:
		return hashFloat64(state, ptr, 8)
	case Complex64:
		state = hashFloat32(state, ptr, 4)
		state = hashFloat32(state, unsafe.Add(ptr, 4), 4)
		return state
	case Complex128:
		state = hashFloat64(state, ptr, 8)
		state = hashFloat64(state, unsafe.Add(ptr, 8), 8)
		return state
	case String:
		return hashStringPtr(state, ptr, unsafe.Sizeof(""))
	case Array:
		len := t.Len()
		var hash uint32
		if len > 0 {
			elem := t.elem()
			elemSize := elem.Size()
			for {
				hash = elem.hash(state, ptr)
				len--
				if len == 0 {
					break
				}
				ptr = unsafe.Add(ptr, elemSize)
			}
		}
		return hash
	case Struct:
		st := (*structType)(unsafe.Pointer(t.underlying()))
		var hash uint32
		for i := range st.numField {
			field := structFieldAt(st, int(i))
			_, name, offset := field.decode()
			if name == "_" {
				continue
			}
			hash = field.fieldType.hash(state, unsafe.Add(ptr, offset))
		}
		return hash
	case Interface:
		return hashInterface(state, ptr, unsafe.Sizeof(any(nil)))
	}
	panicUncomparable()
	return 0
}

// NOTE: This must be kept in sync with runtime.
type hashState = uint32

//go:linkname hashStringPtr runtime.hashStringPtr
func hashStringPtr(state hashState, ptr unsafe.Pointer, size uintptr) hashState

//go:linkname hashUintptr runtime.hashUintptr
func hashUintptr(state hashState, v uintptr) hashState

//go:linkname hashBytes runtime.hashBytes
func hashBytes(state hashState, ptr unsafe.Pointer, size uintptr) hashState

//go:linkname hashFloat32 runtime.hashFloat32
func hashFloat32(state hashState, ptr unsafe.Pointer, size uintptr) hashState

//go:linkname hashFloat64 runtime.hashFloat64
func hashFloat64(state hashState, ptr unsafe.Pointer, size uintptr) hashState
