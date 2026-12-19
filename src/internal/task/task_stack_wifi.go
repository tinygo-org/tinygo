//go:build esp8266 && esp8266_wifi

package task

import "unsafe"

// StartTask starts a cooperative task with an arbitrary entry point.
func StartTask(fn uintptr, args unsafe.Pointer, stackSize uintptr) {
	start(fn, args, stackSize)
}
