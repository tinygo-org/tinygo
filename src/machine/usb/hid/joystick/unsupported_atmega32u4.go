//go:build atmega32u4

package joystick

// The report queue is small on this chip and this package does not wait for space.
var _ = usb_joystick_is_not_supported_on_the_atmega32u4
