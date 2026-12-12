//go:build esp32 || esp32s3

package machine

import (
	"runtime/interrupt"
	_ "unsafe"
)

// Implemented in package runtime, which parks the other core in IRAM.

//go:linkname flashSafeEnter runtime.espEnterFlashSafeSection
func flashSafeEnter() (interrupt.State, bool)

//go:linkname flashSafeExit runtime.espExitFlashSafeSection
func flashSafeExit(state interrupt.State, multicore bool)
