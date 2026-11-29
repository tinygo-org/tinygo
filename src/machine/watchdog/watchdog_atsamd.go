//go:build sam && (atsamd21 || atsamd51 || atsame5x)

package watchdog

// period returns the WDT period setting for a 1.024kHz clock. The period is
// a power of two, starting at 8 / 1024ths of a second.
func period(timeoutMillis uint32) uint8 {
	cycles := int((int64(timeoutMillis) * 1024) / 1000)

	period := uint8(0)
	cfgCycles := 8
	for cfgCycles < cycles {
		period++
		cfgCycles <<= 1

		if period >= 0xB {
			break
		}
	}
	return period
}
