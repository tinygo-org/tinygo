//go:build avr

package hid

const bufferSize = 8
const txAttempts = 100000
const txPacketBufferSize = 0

type txGeneration struct {
	value uint32
}

func (g txGeneration) get() uint32 { return g.value }
func (g *txGeneration) advance()   { g.value++ }
