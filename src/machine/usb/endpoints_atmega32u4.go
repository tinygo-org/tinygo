//go:build atmega32u4

package usb

// Each endpoint has a single direction, so IN and OUT need different numbers.
// See UECFG0X.EPDIR in section 22.18.2, page 287 of the ATmega16U4/32U4 datasheet.
const (
	CDC_ENDPOINT_IN  = 3
	HID_ENDPOINT_IN  = 4 // for Interrupt In
	HID_ENDPOINT_OUT = 5 // for Interrupt Out
)
