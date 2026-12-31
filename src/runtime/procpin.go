//go:build !am335x && !bcm2711 && !bcm2835 && !bcm2836 && !bcm2837

package runtime

import (
	"runtime/interrupt"
	_ "unsafe" // for go:linkname
)

//go:linkname procPin sync/atomic.runtime_procPin
func procPin() int {
	mask := interrupt.Disable()
	procPinnedMask[currentCPU()] = mask
	return 0
}

//go:linkname procUnpin sync/atomic.runtime_procUnpin
func procUnpin() {
	interrupt.Restore(procPinnedMask[currentCPU()])
}
