//go:build py32f403xx

package machine

import (
	"runtime/volatile"
	"unsafe"
)

var deviceID [12]byte
var deviceIDCached bool

// DeviceID returns the 96-bit factory identifier in memory-byte order.
// Startup caches it before clock setup using Puya's LL_GetUID_Word access pattern.
func DeviceID() []byte {
	if !deviceIDCached {
		for i := range 3 {
			word := (*volatile.Register32)(unsafe.Pointer(uintptr(0x1fff5800 + 4*i))).Get()
			for j := range 4 {
				deviceID[4*i+j] = byte(word >> (8 * j))
			}
		}
		deviceIDCached = true
	}
	return deviceID[:]
}
