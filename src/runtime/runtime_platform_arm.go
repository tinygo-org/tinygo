//go:build baremetal && arm && !cortexm && !tinygo.riscv && !avr && !xtensa && !qemu && platformhooks

package runtime

import "unsafe"

// Address 16 is in the ARM exception vector area, below the program image.
const zeroSizeAllocPtr uintptr = 16

//go:extern _sbss
var _sbss [0]byte

//go:extern _ebss
var _ebss [0]byte

func platformExit(code int)

//export main
func main() {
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

func exit(code int) {
	platformExit(code)
}

func abort() {
	platformExit(1)
}
