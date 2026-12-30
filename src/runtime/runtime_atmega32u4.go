//go:build avr && atmega32u4

package runtime

import (
	"device/avr"
	_ "machine/usb/cdc"
)

// The bootloader can start the program with USB and its interrupts still on.
// Reset USB to its power-on state, see datasheet 21.6.2 and 21.13.1 (pages 260, 267).
func initUSB() {
	avr.UDIEN.Set(0)
	avr.UDINT.Set(0)
	avr.USBCON.Set(avr.USBCON_FRZCLK)
	avr.USBINT.Set(0)
}
