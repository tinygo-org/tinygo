//go:build !atmega32u4 && (machine.usb || (esp32s3 && usbotg) || (ra4m1 && serial.usb) || (py32f403xx && py32f403_usb))

package machine

import "unsafe"

const usbTransBufferSize = 255

// newEndpointBuffer allocates a word aligned packet buffer, like the go:align 4
// static buffer in usb.go. A [64]uint8 allocation can have an alignment of 1.
func newEndpointBuffer() *[64]uint8 {
	return (*[64]uint8)(unsafe.Pointer(new([16]uint32)))
}
