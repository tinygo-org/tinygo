//go:build !(esp32 || esp32s3)

package task

// StackSpillBelowSP is how far below the stack pointer the live part of a stack starts.
const StackSpillBelowSP = 0
