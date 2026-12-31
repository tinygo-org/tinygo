//go:build !avr

package hid

import "machine/usb"

const bufferSize = 128
const txAttempts = 1
const txPacketBufferSize = usb.EndpointPacketSize

type txGeneration struct{}

func (txGeneration) get() uint32 { return 0 }
func (*txGeneration) advance()   {}
