//go:build (arm && !baremetal && !tinygo.wasm) || (arm && arm7tdmi) || (arm && (bcm2711 || bcm2835 || bcm2836 || bcm2837 || am335x)) || (baremetal && arm && !cortexm && !tinygo.riscv && !avr && !xtensa && !qemu && platformhooks)

package runtime

const GOARCH = "arm"

// The bitness of the CPU (e.g. 8, 32, 64).
const TargetBits = 32

const deferExtraRegs = 1 // the frame pointer

const callInstSize = 4 // "bl someFunction" is 4 bytes

const (
	linux_MAP_ANONYMOUS = 0x20
	linux_SIGBUS        = 7
	linux_SIGFPE        = 8
	linux_SIGILL        = 4
	linux_SIGSEGV       = 11
)

// Align on the maximum alignment for this platform (double).
func align(ptr uintptr) uintptr {
	return (ptr + 7) &^ 7
}

func getCurrentStackPointer() uintptr {
	return uintptr(stacksave())
}
