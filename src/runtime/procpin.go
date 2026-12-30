//go:build !am335x && !bcm2711 && !bcm2835 && !bcm2836 && !bcm2837

package runtime

import (
	"runtime/interrupt"
	_ "unsafe" // for go:linkname
)

// procPinnedMask is accessed only while interrupts are disabled.
var procPinnedMask interrupt.State

//go:linkname procPin sync/atomic.runtime_procPin
func procPin() int {
	procPinnedMask = interrupt.Disable()
	return 0
}

//go:linkname procUnpin sync/atomic.runtime_procUnpin
func procUnpin() {
	interrupt.Restore(procPinnedMask)
}
