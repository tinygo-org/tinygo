//go:build !avr

package hid

const bufferSize = 128
const txAttempts = 1

type txGeneration struct{}

func (txGeneration) get() uint32 { return 0 }
func (*txGeneration) advance()   {}
