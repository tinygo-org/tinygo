//go:build baremetal && !(sam && (atsamd21 || atsamd51 || atsame5x))

package cdc

import _ "unsafe"

//go:linkname scheduleBootloader machine.EnterBootloader
func scheduleBootloader()

func cancelBootloader() {
	// TODO: delay the reset until the host completes its requests
}
