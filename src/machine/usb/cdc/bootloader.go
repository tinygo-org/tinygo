//go:build baremetal && !rp2040 && !rp2350 && !(sam && (atsamd21 || atsamd51 || atsame5x))

package cdc

import "machine"

func scheduleBootloader() {
	machine.EnterBootloader()
}

func cancelBootloader() {
	// TODO: delay the reset until the host completes its requests
}
