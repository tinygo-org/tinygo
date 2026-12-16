//go:build (scheduler.tasks || scheduler.cores) && !(esp32 || esp32s3)

package task

// The live part of a paused stack starts at the saved stack pointer.
const spillBelowSP = 0
