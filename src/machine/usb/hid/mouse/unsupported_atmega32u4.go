//go:build atmega32u4

package mouse

// The report queue is small on this chip and this package does not wait for space.
var _ = usb_mouse_is_not_supported_on_the_atmega32u4
