package hashmap

import _ "unsafe"

func randUintptr() uintptr {
	if uint64(^uintptr(0)) <= uint64(^uint32(0)) {
		return uintptr(rand32())
	} else {
		return uintptr(rand64())
	}
}

//go:linkname rand32 runtime.fastrand
func rand32() uint32

//go:linkname rand64 runtime.fastrand64
func rand64() uint64
