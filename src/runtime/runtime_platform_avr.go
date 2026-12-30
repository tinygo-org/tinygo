//go:build baremetal && avr && !qemu && platformhooks

package runtime

import (
	"device/avr"
	"unsafe"
)

//go:extern _sbss
var _sbss [0]byte

//go:extern _ebss
var _ebss [0]byte

//export main
func main() {
	preinit()
	run()
	exit(0)
}

func preinit() {
	ptr := unsafe.Pointer(&_sbss)
	for ptr != unsafe.Pointer(&_ebss) {
		*(*uint8)(ptr) = 0
		ptr = unsafe.Add(ptr, 1)
	}
}

func waitForEvents() {
	avr.Sleep()
}

func exit(code int) {
	abort()
}

func abort() {
	avr.CLI()
	for {
		avr.Sleep()
	}
}
