//go:build machine.deepsleep

// Package deepsleep powers the chip down until a timer or a pin wakes it.
//
// The wake is a reset, so the program starts again from main and
// machine.ResetReason returns machine.ResetDeepSleep. Values that must
// survive go in the retained registers, see WriteRetained.
//
// With no wake source set, only a reset wakes the chip. The board then
// needs a reset before it can be flashed.
package deepsleep

import (
	"errors"
	"machine"
	"time"
)

var (
	ErrTimer    = errors.New("deepsleep: timer wake not supported")
	ErrPin      = errors.New("deepsleep: pin cannot wake the chip")
	ErrDuration = errors.New("deepsleep: negative duration")
)

// Ensure every supported chip implements the full API.
var (
	_ func(time.Duration) error     = WakeAfter
	_ func(machine.Pin, bool) error = WakeOnPin
	_ func() error                  = Sleep
	_ func(int) uint32              = ReadRetained
	_ func(int, uint32)             = WriteRetained
)

const _ = RetainedCount

// durationTicks converts d to ticks of a clock at hz without overflow.
func durationTicks(d time.Duration, hz uint64) uint64 {
	us := uint64(d / time.Microsecond)
	return us/1_000_000*hz + us%1_000_000*hz/1_000_000
}
