//go:build (arm && !baremetal && !tinygo.wasm) || (arm && arm7tdmi) || (arm && (bcm2711 || bcm2835 || bcm2836 || bcm2837 || am335x))

package runtime

const GOARCH = "arm"

// The bitness of the CPU (e.g. 8, 32, 64).
const TargetBits = 32

const deferExtraRegs = 1 // the frame pointer

const callInstSize = 4 // "bl someFunction" is 4 bytes

// preferStaticAligned indicates that the runtime should prefer unaligned load/store instructions over unaligned instructions.
const preferStaticAligned = false

// preferDynamicAligned indicates that the runtime should attempt to align loads/stores even if they will use an unaligned instruction.
const preferDynamicAligned = true

// isBigEndian indicates whether the CPU is big-endian.
const isBigEndian = false

// hasFastReverseBytes indicates whether bits.ReverseBytes is fast.
const hasFastReverseBytes = true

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
