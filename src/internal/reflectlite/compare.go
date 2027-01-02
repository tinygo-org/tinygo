package reflectlite

import (
	"internal/abi"
	"unsafe"
)

//go:linkname interfaceEqual runtime.interfaceEqual
//go:attribute compares-type-data
func interfaceEqual(x, y any) bool {
	xt, xv := abi.DecomposeInterface(x)
	yt, yv := abi.DecomposeInterface(y)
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

//go:attribute compares-type-data
func (t *RawType) equal(x, y unsafe.Pointer) bool {
	if t.isBinary() {
		return memCompareBytes(x, y, t.Size())
	}
	switch t.Kind() {
	case Float32:
		return memCompareFloat32(x, y, 4)
	case Float64:
		return memCompareFloat64(x, y, 8)
	case Complex64:
		return *(*complex64)(x) == *(*complex64)(y)
	case Complex128:
		return *(*complex128)(x) == *(*complex128)(y)
	case String:
		return memCompareString(x, y, unsafe.Sizeof(""))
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
		return memCompareInterface(x, y, unsafe.Sizeof(any(nil)))
	}
	panicUncomparable()
	return false
}

//go:attribute reads-type-data
func (t *RawType) reflectEqual(x, y unsafe.Pointer) bool {
	if t.isBinary() {
		return memCompareBytes(x, y, t.Size())
	}
	switch t.Kind() {
	case Float32:
		return memCompareFloat32(x, y, 4)
	case Float64:
		return memCompareFloat64(x, y, 8)
	case Complex64:
		return *(*complex64)(x) == *(*complex64)(y)
	case Complex128:
		return *(*complex128)(x) == *(*complex128)(y)
	case String:
		return memCompareString(x, y, unsafe.Sizeof(""))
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
		xt, xv := abi.DecomposeInterface(*(*any)(x))
		yt, yv := abi.DecomposeInterface(*(*any)(y))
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

//go:linkname memCompareBytes runtime.memCompareBytes
func memCompareBytes(x, y unsafe.Pointer, size uintptr) bool

//go:linkname memCompareFloat32 runtime.memCompareFloat32
func memCompareFloat32(x, y unsafe.Pointer, size uintptr) bool

//go:linkname memCompareFloat64 runtime.memCompareFloat64
func memCompareFloat64(x, y unsafe.Pointer, size uintptr) bool

//go:linkname memCompareString runtime.memCompareString
func memCompareString(x, y unsafe.Pointer, size uintptr) bool

//go:linkname memCompareInterface runtime.memCompareInterface
func memCompareInterface(x, y unsafe.Pointer, size uintptr) bool

//go:linkname hashmapInterfaceHash runtime.hashmapInterfaceHash
//go:attribute compares-type-data
func hashmapInterfaceHash(ptr unsafe.Pointer, size uintptr, seed uintptr) uint32 {
	typecode, value := abi.DecomposeInterface(*(*any)(ptr))
	t := (*RawType)(typecode)
	if t == nil {
		// nil interface
		return 0
	}
	if !t.Comparable() {
		panicUncomparable()
	}
	typeHash := hash32(unsafe.Pointer(new(t)), unsafe.Sizeof(t), seed)
	if t.Size() <= unsafe.Sizeof(unsafe.Pointer(nil)) {
		value = unsafe.Pointer(new(value))
	}
	return hashCombine(typeHash, t.hash(value, seed))
}

func (t *RawType) hashmapHashSlow(ptr unsafe.Pointer, size uintptr, seed uintptr) uint32 {
	return t.hash(ptr, seed)
}

//go:attribute compares-type-data
func (t *RawType) hash(ptr unsafe.Pointer, seed uintptr) uint32 {
	if t.isBinary() {
		return hash32(ptr, t.Size(), seed)
	}
	switch t.Kind() {
	case Float32:
		return hashmapFloat32Hash(ptr, 4, seed)
	case Float64:
		return hashmapFloat64Hash(ptr, 8, seed)
	case Complex64:
		return hashCombine(
			hashmapFloat32Hash(ptr, 4, seed),
			hashmapFloat32Hash(unsafe.Add(ptr, 4), 4, seed),
		)
	case Complex128:
		return hashCombine(
			hashmapFloat64Hash(ptr, 8, seed),
			hashmapFloat64Hash(unsafe.Add(ptr, 8), 8, seed),
		)
	case String:
		return hashmapStringPtrHash(ptr, unsafe.Sizeof(""), seed)
	case Array:
		len := t.Len()
		var hash uint32
		if len > 0 {
			elem := t.elem()
			elemSize := elem.Size()
			for {
				hash = hashCombine(hash, elem.hash(ptr, seed))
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
			hash = hashCombine(hash, field.fieldType.hash(unsafe.Add(ptr, offset), seed))
		}
		return hash
	case Interface:
		return hashmapInterfaceHash(ptr, unsafe.Sizeof(any(nil)), seed)
	}
	panicUncomparable()
	return 0
}

//go:linkname hash32 runtime.hash32
func hash32(ptr unsafe.Pointer, n, seed uintptr) uint32

//go:linkname hashmapStringPtrHash runtime.hashmapStringPtrHash
func hashmapStringPtrHash(sptr unsafe.Pointer, size uintptr, seed uintptr) uint32

//go:linkname hashmapFloat32Hash runtime.hashmapFloat32Hash
func hashmapFloat32Hash(ptr unsafe.Pointer, size uintptr, seed uintptr) uint32

//go:linkname hashmapFloat64Hash runtime.hashmapFloat64Hash
func hashmapFloat64Hash(ptr unsafe.Pointer, size uintptr, seed uintptr) uint32

//go:linkname hashCombine runtime.hashCombine
func hashCombine(a, b uint32) uint32
