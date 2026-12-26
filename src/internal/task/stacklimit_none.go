//go:build !(cortexm33 && (scheduler.tasks || scheduler.cores))

package task

// HasStackLimit reports whether the hardware checks the goroutine stack limit.
const HasStackLimit = false

func setStackLimit(limit uintptr) {}
