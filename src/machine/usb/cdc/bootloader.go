//go:build baremetal && !rp2040 && !rp2350

package cdc

import "machine"

func scheduleBootloader() {
	machine.EnterBootloader()
}

func cancelBootloader() {
	// TODO: delay the reset until the host completes its requests
}
