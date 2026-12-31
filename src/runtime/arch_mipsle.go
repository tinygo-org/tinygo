package runtime

const GOARCH = "mipsle"

// The bitness of the CPU (e.g. 8, 32, 64).
const TargetBits = 32

const deferExtraRegs = 1 // the frame pointer

const callInstSize = 8 // "jal someFunc" is 4 bytes, plus a MIPS delay slot

// hasFastUnaligned indicates whether the target has instructions for unaligned load/store.
// MIPS can use a LWL/LWR pair.
const hasFastUnaligned = true

// preferStaticAligned indicates that the runtime should prefer unaligned load/store instructions over unaligned instructions.
// A LW instruction is cheaper than an LWL/LWR pair.
const preferStaticAligned = true

// preferDynamicAligned indicates that the runtime should attempt to align loads/stores even if they will use an unaligned instruction.
const preferDynamicAligned = false

// isBigEndian indicates whether the CPU is big-endian.
const isBigEndian = false

// hasFastReverseBytes indicates whether bits.ReverseBytes is fast.
const hasFastReverseBytes = false

const (
	linux_MAP_ANONYMOUS = 0x800
	linux_SIGBUS        = 10
	linux_SIGFPE        = 8
	linux_SIGILL        = 4
	linux_SIGSEGV       = 11
)

// It appears that MIPS has a maximum alignment of 8 bytes.
func align(ptr uintptr) uintptr {
	return (ptr + 7) &^ 7
}

func getCurrentStackPointer() uintptr {
	return uintptr(stacksave())
}
