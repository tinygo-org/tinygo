//go:build (rp2040 || rp2350) && !scheduler.cores

package runtime

import "runtime/interrupt"

func rp2EnterFlashSafeSection() (interrupt.State, bool) {
	return interrupt.Disable(), false
}

func rp2ExitFlashSafeSection(state interrupt.State, _ bool) {
	interrupt.Restore(state)
}

func rp2FlashSafeInterruptHandler() {
	// No-op on single-core schedulers.
}

func rp2SetInterruptCore0(irq, priority uint32, enable bool) {
	rp2SetInterrupt(rp2InterruptRequest(irq, priority, enable))
}

func rp2InterruptRequestHandler() {
	// No-op on single-core schedulers.
}
