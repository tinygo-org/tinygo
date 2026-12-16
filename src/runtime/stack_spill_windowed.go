//go:build esp32 || esp32s3

package runtime

// The Xtensa windowed ABI spills the a0-a3 registers of the caller of a
// function into the 16 bytes below the stack pointer of that function. So the
// live part of a stack starts 16 bytes below the stack pointer.
const stackSpillBelowSP = 16
