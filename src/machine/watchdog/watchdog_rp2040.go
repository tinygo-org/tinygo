//go:build rp2040

package watchdog

// The watchdog counts down twice per tick, see errata RP2040-E1.
const xFactor = 2
