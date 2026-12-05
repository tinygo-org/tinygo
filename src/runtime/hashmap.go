package runtime

// This is a hashmap implementation for the map[T]T type.
// It is very roughly based on the implementation of the Go hashmap:
//
//     https://golang.org/src/runtime/map.go

import (
	"internal/hashmap"
	"internal/reflectlite"
	"unsafe"
)

// These wrappers are used by the compiler to implement map access.

type (
	hashState           = hashmap.Hash
	hashmapLayout       = hashmap.Layout
	hashmapState        = hashmap.Map
	hashmapIterator     = hashmap.Iterator
	hashmapBucketHeader = hashmap.BucketHeader
)

const (
	hashmapBucketSlots        = hashmap.BucketSlots
	hashmapMaxInlineKeySize   = hashmap.MaxInlineKeySize
	hashmapMaxInlineValueSize = hashmap.MaxInlineValueSize
)

func hashmapMake(l *hashmap.Layout, sizeHint uintptr) *hashmap.Map {
	return l.Make(sizeHint)
}

func hashmapLen(m *hashmap.Map) int {
	return m.Len()
}

func hashmapNext(m *hashmap.Map, l *hashmap.Layout, it *hashmap.Iterator) (key, value unsafe.Pointer) {
	return m.Next(l, it)
}

func hashmapClear(m *hashmap.Map, l *hashmap.Layout) {
	m.Clear(l)
}

func hashmapSet(m *hashmap.Map, l *hashmap.Layout, key unsafe.Pointer) unsafe.Pointer {
	return m.Set(l, key)
}

func hashmapDelete(m *hashmap.Map, l *hashmap.Layout, key unsafe.Pointer) {
	m.Delete(l, key)
}

func hashmapGet(m *hashmap.Map, l *hashmap.Layout, key unsafe.Pointer) unsafe.Pointer {
	return m.Get(l, key)
}

func hashmapStringDelete(m *hashmap.Map, l *hashmap.Layout, key string) {
	m.Delete(l, unsafe.Pointer(&key))
}

func hashmapStringGet(m *hashmap.Map, l *hashmap.Layout, key string) unsafe.Pointer {
	return m.Get(l, unsafe.Pointer(&key))
}

// These functions are implemented by internal/hashmap and internal/reflectlite.
// They are linknamed here so that the compiler can find them.

func hashInterfacePtr(state hashmap.Hash, ptr unsafe.Pointer, size uintptr) hashmap.Hash

func hashFloat32Ptr(state hashmap.Hash, ptr unsafe.Pointer, size uintptr) hashmap.Hash

func hashFloat64Ptr(state hashmap.Hash, ptr unsafe.Pointer, size uintptr) hashmap.Hash

func hashStringPtr(state hashmap.Hash, ptr unsafe.Pointer, size uintptr) hashmap.Hash

//go:linkname hashBytes (internal/hashmap.Hash).Bytes
func hashBytes(state hashmap.Hash, ptr unsafe.Pointer, size uintptr) hashmap.Hash

func hashNothing(state hashmap.Hash, ptr unsafe.Pointer, size uintptr) hashmap.Hash {
	return state
}

func panicUnhashable(t *reflectlite.RawType) {
	runtimePanic(plainError(runtimeErrorPrefix + "hash of unhashable type " + t.String()))
}
