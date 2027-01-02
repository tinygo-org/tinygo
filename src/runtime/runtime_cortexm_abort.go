//go:build cortexm && (!nxp || lpc18xx) && !qemu && !rp2040js

package runtime

import (
	"device/arm"
)

func exit(code int) {
	abort()
}

func abort() {
	// lock up forever
	// Use arm.Asm here. LLVM does not inline abort when it calls arm.WFI.
	for {
		arm.Asm("wfi")
	}
}
