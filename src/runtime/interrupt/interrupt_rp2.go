//go:build rp2040 || rp2350

package interrupt

import _ "unsafe"

// setCore0 enables or disables irq in the NVIC of core 0. Package machine
// reaches it through a linkname.
func setCore0(irq Interrupt, priority uint32, enable bool) {
	rp2SetInterruptCore0(uint32(irq.num), priority, enable)
}

//go:linkname rp2SetInterruptCore0 runtime.rp2SetInterruptCore0
func rp2SetInterruptCore0(irq, priority uint32, enable bool)
