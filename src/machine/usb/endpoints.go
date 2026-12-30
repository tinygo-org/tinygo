//go:build !atmega32u4

package usb

const (
	CDC_ENDPOINT_IN  = 2
	HID_ENDPOINT_IN  = 3 // for Interrupt In
	HID_ENDPOINT_OUT = 3 // for Interrupt Out
)
