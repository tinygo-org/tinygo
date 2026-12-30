//go:build avr && !avrtiny && serial.usb && !platformhooks

package runtime

import "device/avr"

func abort() {
	// Keep interrupts on so that USB still answers and can reset into the bootloader.
	avr.SEI()
	for {
		avr.Sleep()
	}
}
