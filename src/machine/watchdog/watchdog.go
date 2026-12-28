//go:build machine.watchdog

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

// Configure the watchdog.
//
// This function should not be called after the watchdog is started and on
// some platforms attempting to reconfigure after starting the watchdog
// is explicitly forbidden / will not work.
func Configure(config Config) error {
	return configure(min(config.TimeoutMillis, MaxTimeout))
}

// Ensure every supported chip implements the full API.
var (
	_ func() error = Start
	_ func()       = Update
)
