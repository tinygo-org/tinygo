//go:build esp32c3 || esp32c6 || esp32h2 || esp32p4 || esp32s3

package runtime

import (
	"device/esp"
	"runtime/volatile"
	"unsafe"
)

// interruptMapCore0 returns the interrupt matrix register of core 0 for interrupt
// source irq. The register for source 0 is at the start of INTERRUPT_CORE0.
func interruptMapCore0(irq int) *volatile.Register32 {
	return (*volatile.Register32)(unsafe.Add(unsafe.Pointer(esp.INTERRUPT_CORE0), irq*4))
}
