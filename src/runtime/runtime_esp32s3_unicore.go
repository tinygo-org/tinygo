//go:build esp32s3 && !scheduler.cores

package runtime

import (
	"device"
	"runtime/interrupt"
)

// PS.INTLEVEL and PS.EXCM, ESP-IDF xtensa/corebits.h PS_INTLEVEL_MASK and PS_EXCM_MASK.
const psIntMask = 0x1f

// waitForInterrupt halts the core in WAITI 0 until an interrupt. As in schedulerUnlockAndWait,
// interrupts stay disabled from the check up to WAITI, so an interrupt after the check ends it.
func waitForInterrupt(core uint32) {
	state := interrupt.Disable()
	// If the caller masked interrupts, poll as before.
	if state&psIntMask == 0 && interruptPending[core].Get() == 0 {
		device.Asm("waiti 0")
	}
	interrupt.Restore(state)
}
