package reflectlite

import (
	"internal/hashmap"
	"unsafe"
)

// hashFunc returns a hashmap.HashFunc implemenetation for the type.
func (t *RawType) hashFunc() hashmap.HashFunc {
	if t.isBinary() {
		return hashmap.HashBytesIndirect
	} else {
		return t.hash
	}
}

// hash implements hashmap.HashFunc for an arbitrary type.
func (t *RawType) hash(hash hashmap.Hash, ptr unsafe.Pointer, size uintptr) hashmap.Hash {
	return t.hashInner(hash, ptr)
}

// hashInner hashes a value of the given type in memory.
func (t *RawType) hashInner(hash hashmap.Hash, ptr unsafe.Pointer) hashmap.Hash {
	if t.isBinary() {
		return hashmap.HashBytesIndirect(hash, ptr, t.Size())
	}
	switch t.Kind() {
	case Float32:
		return hashmap.HashFloat32Indirect(hash, ptr, 4)
	case Float64:
		return hashmap.HashFloat64Indirect(hash, ptr, 8)
	case Complex64:
		parts := (*[2]float32)(ptr)
		hash = hashmap.HashFloat32Indirect(hash, unsafe.Pointer(&parts[0]), 4)
		hash = hashmap.HashFloat32Indirect(hash, unsafe.Pointer(&parts[1]), 4)
		return hash
	case Complex128:
		parts := (*[2]float64)(ptr)
		hash = hashmap.HashFloat64Indirect(hash, unsafe.Pointer(&parts[0]), 8)
		hash = hashmap.HashFloat64Indirect(hash, unsafe.Pointer(&parts[1]), 8)
		return hash
	case String:
		return hashmap.HashStringIndirect(hash, ptr, unsafe.Sizeof(""))
	case Array:
		elem := t.elem()
		elemSize := elem.Size()
		for i := range uintptr(t.Len()) {
			hash = elem.hashInner(hash, unsafe.Add(ptr, i*elemSize))
		}
		return hash
	case Struct:
		// TODO: optimize field access
		for i := range t.NumField() {
			field := t.rawField(i)
			if field.Name == "_" {
				continue
			}
			hash = field.Type.hashInner(hash, unsafe.Add(ptr, field.Offset))
		}
		return hash
	case Interface:
		return hashInterfaceIndirect(hash, ptr, unsafe.Sizeof((any)(nil)))
	default:
		panicUnhashable(t)
		return hash // unreachable
	}
}

//go:nobounds
//go:linkname hashInterfaceIndirect runtime.hashInterfacePtr
func hashInterfaceIndirect(hash hashmap.Hash, ptr unsafe.Pointer, size uintptr) hashmap.Hash {
	src := (*rawInterface)(ptr)
	t := src.t
	hash = hash.Pointer(unsafe.Pointer(t))
	if t == nil {
		return hash
	}
	if !t.Comparable() {
		panicUnhashable(t)
	}
	typeSize := t.Size()
	vp := unsafe.Pointer(&src.v)
	if typeSize > unsafe.Sizeof(ptr) {
		vp = src.v
	}
	return t.hash(hash, vp, typeSize)
}

//go:linkname panicUnhashable runtime.panicUnhashable
func panicUnhashable(t *RawType)

// equalFunc returns a hashmap.EqualFunc implemenetation for the type.
func (t *RawType) equalFunc() hashmap.EqualFunc {
	if t.isBinary() {
		return memCompareBytes
	} else {
		return t.memCompare
	}
}

// memCompare implements hashmap.EqualFunc for an arbitrary type.
func (t *RawType) memCompare(x, y unsafe.Pointer, size uintptr) bool {
	return t.memCompareInner(x, y)
}

// memCompareInnner compares two memory values of the given type for equality.
func (t *RawType) memCompareInner(x, y unsafe.Pointer) bool {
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
		elem := t.elem()
		elemSize := elem.Size()
		for i := range uintptr(t.Len()) {
			offset := i * elemSize
			if !elem.memCompareInner(unsafe.Add(x, offset), unsafe.Add(y, offset)) {
				return false
			}
		}
		return true
	case Struct:
		// TODO: optimize field access
		for i := range t.NumField() {
			field := t.rawField(i)
			if field.Name == "_" {
				continue
			}
			if !field.Type.memCompareInner(unsafe.Add(x, field.Offset), unsafe.Add(y, field.Offset)) {
				return false
			}
		}
		return true
	case Interface:
		return memCompareInterface(x, y, unsafe.Sizeof((any)(nil)))
	default:
		panicUncomparable()
		return false
	}
}

//go:linkname memCompareBytes runtime.memCompareBytes
func memCompareBytes(x, y unsafe.Pointer, size uintptr) bool

//go:linkname memCompareFloat32 runtime.memCompareFloat32
func memCompareFloat32(x, y unsafe.Pointer, size uintptr) bool

//go:linkname memCompareFloat64 runtime.memCompareFloat64
func memCompareFloat64(x, y unsafe.Pointer, size uintptr) bool

//go:linkname memCompareString runtime.memCompareString
func memCompareString(x, y unsafe.Pointer, size uintptr) bool

//go:nobounds
//go:linkname memCompareInterface runtime.memCompareInterface
func memCompareInterface(x, y unsafe.Pointer, size uintptr) bool {
	xi := (*rawInterface)(x)
	yi := (*rawInterface)(y)

	xt := xi.t
	yt := yi.t
	if xt != yt {
		// The interfaces are not equal because the types differ.
		return false
	}
	if xt == nil {
		// nil == nil
		return true
	}
	if !xt.Comparable() {
		panicUncomparable()
	}

	typeSize := xt.Size()
	xp := unsafe.Pointer(&xi.v)
	yp := unsafe.Pointer(&yi.v)
	if typeSize > unsafe.Sizeof(unsafe.Pointer(nil)) {
		xp = xi.v
		yp = yi.v
	}
	return xt.memCompare(xp, yp, typeSize)
}

// interfaceEqual is used by the compiler to compare interfaces.
//
//go:linkname interfaceEqual runtime.interfaceEqual
func interfaceEqual(x, y any) bool {
	xtc, xv := decomposeInterface(x)
	xt := (*RawType)(xtc)
	ytc, yv := decomposeInterface(y)
	yt := (*RawType)(ytc)

	if xt != yt {
		// The interfaces are not equal because the types differ.
		return false
	}
	if xt == nil {
		// nil == nil
		return true
	}
	if !xt.Comparable() {
		panicUncomparable()
	}

	size := xt.Size()
	if size <= unsafe.Sizeof(xv) {
		xBuf := xv
		yBuf := yv
		return xt.memCompare(unsafe.Pointer(&xBuf), unsafe.Pointer(&yBuf), size)
	}
	return xt.memCompare(xv, yv, size)
}

//go:linkname panicUncomparable runtime.panicUncomparable
func panicUncomparable()

type rawInterface struct {
	t *RawType
	v unsafe.Pointer
}
