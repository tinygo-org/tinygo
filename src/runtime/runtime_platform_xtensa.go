//go:build baremetal && xtensa && !qemu && platformhooks

package runtime

import (
	"device"
	"unsafe"
)

//go:extern _sbss
var _sbss [0]byte

//go:extern _ebss
var _ebss [0]byte

//export main
func main() {
	platformPreinit()
	preinit()
	run()
	exit(0)
}

func preinit() {
	ptr := unsafe.Pointer(&_sbss)
	for ptr != unsafe.Pointer(&_ebss) {
		*(*uint32)(ptr) = 0
		ptr = unsafe.Add(ptr, 4)
	}
}

func waitForEvents() {
	device.Asm("waiti 0")
}

func exit(code int) {
	abort()
}

func abort() {
	for {
		device.Asm("waiti 0")
	}
}
