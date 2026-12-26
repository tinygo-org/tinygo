//go:build baremetal && arm && cortexr

package interrupt

import "device/arm"

// State represents the previous global interrupt state (the CPSR I bit).
type State uintptr

// Disable disables all interrupts and returns the previous interrupt state.
func Disable() (state State) {
	return State(arm.DisableInterrupts())
}

// Restore restores interrupts to what they were before Disable was called.
func Restore(state State) {
	arm.EnableInterrupts(uintptr(state))
}

// In returns whether the CPU is currently executing in IRQ or FIQ mode.
func In() bool {
	mode := arm.CPSR() & 0x1F
	return mode == 0x12 || mode == 0x11
}
