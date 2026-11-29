//go:build nrf52840 || nrf52833 || rp2040 || rp2350 || atsamd21 || atsamd51 || atsame5x || stm32 || esp32 || esp32c3 || esp32c6 || esp32s3

// Package watchdog provides access to the hardware watchdog timer.
//
// Once started, Update must be called before the timeout expires or the
// chip resets.
package watchdog

// Config holds configuration for the watchdog timer.
type Config struct {
	// The timeout (in milliseconds) before the watchdog fires.
	//
	// If the requested timeout exceeds MaxTimeout it will be rounded
	// down.
	TimeoutMillis uint32
}

// Ensure every supported chip implements the full API.
var (
	_ func(Config) error = Configure
	_ func() error       = Start
	_ func()             = Update
)

const _ = MaxTimeout
