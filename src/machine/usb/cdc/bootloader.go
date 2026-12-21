//go:build baremetal && !rp2040 && !rp2350

package cdc

import _ "unsafe"

//go:linkname scheduleBootloader machine.EnterBootloader
func scheduleBootloader()

func cancelBootloader() {
	// TODO: delay the reset until the host completes its requests
}
