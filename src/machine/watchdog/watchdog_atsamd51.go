//go:build (sam && atsamd51) || (sam && atsame5x)

package watchdog

import "device/sam"

const (
	// MaxTimeout in milliseconds (16s)
	MaxTimeout = (16384 * 1000) / 1024 // CYC16384/1024kHz
)

// Configure the watchdog.
//
// This function should not be called after the watchdog is started and on
// some platforms attempting to reconfigure after starting the watchdog
// is explicitly forbidden / will not work.
func Configure(config Config) error {
	sam.WDT.CONFIG.Set(period(config.TimeoutMillis) << sam.WDT_CONFIG_PER_Pos)
	return nil
}

// Start starts the watchdog.
func Start() error {
	sam.WDT.CTRLA.SetBits(sam.WDT_CTRLA_ENABLE)
	return nil
}

// Update the watchdog, indicating that the app is healthy.
func Update() {
	sam.WDT.CLEAR.Set(sam.WDT_CLEAR_CLEAR_KEY)
}
