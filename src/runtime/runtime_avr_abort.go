//go:build avr && !avrtiny && !serial.usb && !platformhooks

package runtime

import "device/avr"

func abort() {
	// Disable interrupts and go to sleep.
	// This can never be awoken except for reset, and is recognized as termination by simavr.
	avr.CLI()
	for {
		avr.Sleep()
	}
}
