//go:build baremetal && cortexr

package runtime

import "device/arm"

// waitForEvents waits for an interrupt. Interrupt handlers must execute SEV, so
// that an interrupt taken just before WFE is not missed.
func waitForEvents() {
	// WFE as a number. The assembler rejects its name if the target disables the
	// ARMv6 features, as multicore targets without shared exclusives do.
	arm.Asm(".inst 0xe320f002")
}
