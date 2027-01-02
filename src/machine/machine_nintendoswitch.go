//go:build nintendoswitch

package machine

import (
	"errors"
	"internal/chacha8rand"
)

const deviceName = "Nintendo Switch"

func (Pin) Configure(PinConfig) {}

func (Pin) Set(bool) {}

func (Pin) Get() bool { return false }

var errNoRNG = errors.New("machine: no entropy source found")

var (
	rng       chacha8rand.State
	rngSeeded bool
)

// GetRNG returns 32 bits of cryptographically secure random data.
func GetRNG() (uint32, error) {
	if !rngSeeded {
		seed, ok := randomSeed()
		if !ok {
			return 0, errNoRNG
		}
		rng.Init64(seed)
		rngSeeded = true
	}
	n, ok := rng.Next()
	if !ok {
		rng.Refill()
		n, _ = rng.Next()
	}
	return uint32(n), nil
}

// randomSeed is provided by the runtime.
func randomSeed() (seed [4]uint64, ok bool)
