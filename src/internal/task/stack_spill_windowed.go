//go:build esp32 || esp32s3

package task

// The Xtensa windowed ABI spills a caller's a0-a3 into the 16 bytes below sp.
// See the Windowed Register Option in the Xtensa ISA Reference Manual.
const StackSpillBelowSP = 16
