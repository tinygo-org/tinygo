//go:build ra4m1

package machine

import (
	"runtime/volatile"
	"unsafe"
)

var deviceID [16]byte

// DeviceID returns the 128-bit unique ID from UIDR0 to UIDR3.
// RA4M1 User's Manual r01uh0887ej0110, sections 44.4.4 and 44.4.5.
func DeviceID() []byte {
	base := (*volatile.Register32)(unsafe.Pointer(uintptr(0x407fb19c))).Get() + 0x14
	for i := range 4 {
		word := (*volatile.Register32)(unsafe.Pointer(uintptr(base + 4*uint32(i)))).Get()
		for j := range 4 {
			deviceID[4*i+j] = byte(word >> (8 * j))
		}
	}
	return deviceID[:]
}
