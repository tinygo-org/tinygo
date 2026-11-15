//go:build avr

package interrupt

import "device/avr"

// Enable enables this interrupt.
func (irq Interrupt) Enable() {
	use(irq)
}

// use keeps irq alive until transform.LowerInterrupts deletes the call.
func use(irq Interrupt)

// State represents the previous global interrupt state.
type State uint8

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
	return State(avr.DisableInterrupts())
}

// Restore restores interrupts to what they were before. Give the previous state
// returned by Disable as a parameter. If interrupts were disabled before
// calling Disable, this will not re-enable interrupts, allowing for nested
// critical sections.
func Restore(state State) {
	avr.EnableInterrupts(uint8(state))
}

// inInterrupt is set by the interrupt vectors in the device package.
var inInterrupt bool

// In returns whether the system is currently in an interrupt.
func In() bool {
	return inInterrupt
}

// enter marks the start of an interrupt and returns the previous state.
func enter() bool {
	prev := inInterrupt
	inInterrupt = true
	return prev
}

// exit restores the state returned by enter.
func exit(prev bool) {
	inInterrupt = prev
}
