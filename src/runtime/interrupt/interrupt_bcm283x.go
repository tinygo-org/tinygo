//go:build bcm2711 || bcm2835 || bcm2836 || bcm2837 || am335x || (baremetal && arm && !cortexm && !cortexr && !tinygo.riscv && !avr && !xtensa && !qemu && platformhooks)

package interrupt

import "device/arm"

// State represents the previous global interrupt state (the CPSR I bit).
type State uintptr

// Disable disables all interrupts and returns the previous interrupt state. It
// can be used in a critical section like this:
//
//	state := interrupt.Disable()
//	// critical section
//	interrupt.Restore(state)
//
// Critical sections can be nested. Make sure to call Restore in the same order
// as you called Disable (this happens naturally with the pattern above).
func Disable() (state State) {
	return State(arm.DisableInterrupts())
}

// Restore restores interrupts to what they were before. Give the previous state
// returned by Disable as a parameter. If interrupts were disabled before
// calling Disable, this will not re-enable interrupts, allowing for nested
// critical sections.
func Restore(state State) {
	arm.EnableInterrupts(uintptr(state))
}

// In returns whether the system is currently in an interrupt. Interrupt
// handlers are not supported yet, so this is always false.
func In() bool {
	return false
}
