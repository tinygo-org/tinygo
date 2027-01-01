package abi

import "unsafe"

// MapGroupSlots matches TinyGo's 8-entry hashmapBucket.
const MapGroupSlots = 8

// MapType is not the type of a TinyGo map. The upstream code of hash/maphash
// needs this declaration to compile, and TinyGo does not call that code.
type MapType struct {
	Hasher func(unsafe.Pointer, uintptr) uintptr
}
