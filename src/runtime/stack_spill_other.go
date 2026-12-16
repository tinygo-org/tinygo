//go:build !(esp32 || esp32s3)

package runtime

// The live part of a stack starts at the stack pointer.
const stackSpillBelowSP = 0
