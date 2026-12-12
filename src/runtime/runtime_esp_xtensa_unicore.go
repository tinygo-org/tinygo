//go:build (esp32 || esp32s3) && !scheduler.cores

package runtime

import "runtime/interrupt"

func espEnterFlashSafeSection() (interrupt.State, bool) {
	return interrupt.Disable(), false
}

func espExitFlashSafeSection(state interrupt.State, _ bool) {
	interrupt.Restore(state)
}
