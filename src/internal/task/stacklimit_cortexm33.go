//go:build cortexm33 && (scheduler.tasks || scheduler.cores)

package task

import "device"

// HasStackLimit reports whether the hardware checks the goroutine stack limit.
const HasStackLimit = true

// setStackLimit makes the CPU fault when PSP goes below limit, a multiple of 8.
// See Armv8-M Architecture Reference Manual section B3.21.
func setStackLimit(limit uintptr) {
	device.AsmFull("msr PSPLIM, {limit}", map[string]interface{}{"limit": limit})
}
