//go:build m68k

package runtime

const GOARCH = "mips" // m68k pretends to be mips, which is also 32-bit big-endian

// The bitness of the CPU (e.g. 8, 32, 64).
const TargetBits = 32

const zeroSizeAllocPtr uintptr = 16 // part of the exception vectors

const deferExtraRegs = 1 // the frame pointer

const callInstSize = 6 // "jsr someFunc" with a 32-bit absolute address

func align(ptr uintptr) uintptr {
	return (ptr + 3) &^ 3
}

func getCurrentStackPointer() uintptr {
	return uintptr(stacksave())
}
