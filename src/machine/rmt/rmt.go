//go:build machine.rmt

package rmt

import (
	"errors"
	"machine"
)

var (
	ErrInvalidResolution = errors.New("rmt: invalid resolution")
	ErrInvalidCarrier    = errors.New("rmt: invalid carrier")
	ErrNotConfigured     = errors.New("rmt: not configured")
	ErrTransmit          = errors.New("rmt: transmit error")
	ErrUnderrun          = errors.New("rmt: refill too late")
)

// Symbol is one RMT RAM word with two levels and a duration in ticks each.
// A duration of 0 ends the transmission.
type Symbol uint32

// NewSymbol packs two pulses into a symbol. Durations are 1 to 32767 ticks
// (IDF hal/include/hal/rmt_types.h rmt_symbol_word_t).
func NewSymbol(level0 bool, ticks0 uint16, level1 bool, ticks1 uint16) Symbol {
	s := uint32(ticks0&0x7fff) | uint32(ticks1&0x7fff)<<16
	if level0 {
		s |= 1 << 15
	}
	if level1 {
		s |= 1 << 31
	}
	return Symbol(s)
}

// Config configures an RMT transmit channel.
type Config struct {
	Pin machine.Pin

	// Ticks per second. The default is 10 MHz.
	Resolution uint32

	// Output level between transmissions.
	IdleLevel bool

	// Carrier modulates the high level, for IR. Zero turns it off.
	CarrierFrequency uint32

	// Carrier duty cycle in percent. The default is 50.
	CarrierDuty uint8
}
