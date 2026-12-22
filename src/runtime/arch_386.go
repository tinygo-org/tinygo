package runtime

const GOARCH = "386"

// The bitness of the CPU (e.g. 8, 32, 64).
const TargetBits = 32

const deferExtraRegs = 4

const callInstSize = 5 // "call someFunction" is 5 bytes

// hasFastUnaligned indicates whether the target has instructions for unaligned load/store.
const hasFastUnaligned = true

// preferStaticAligned indicates that the runtime should prefer unaligned load/store instructions over unaligned instructions.
const preferStaticAligned = false

// preferDynamicAligned indicates that the runtime should attempt to align loads/stores even if they will use an unaligned instruction.
const preferDynamicAligned = false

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

// Align on word boundary.
func align(ptr uintptr) uintptr {
	return (ptr + 15) &^ 15
}

func getCurrentStackPointer() uintptr {
	return uintptr(stacksave())
}
