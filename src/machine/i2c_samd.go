//go:build (sam && atsamd21) || (sam && atsamd51) || (sam && atsame5x)

package machine

import _ "unsafe" // for go:linkname

// i2cTimeout limits each wait on the bus, in nanoseconds. Targets may stretch
// SCL for tens of milliseconds, for example an HTU21D in hold mode takes up
// to 50 ms per measurement, so the limit is set well above that.
const i2cTimeout = 100_000_000

//go:linkname nanotime runtime.nanotime
func nanotime() int64

// i2cCoreFrequency returns the CPU frequency used to size i2cBitDelay.
func i2cCoreFrequency() uint32 {
	return CPUFrequency()
}
