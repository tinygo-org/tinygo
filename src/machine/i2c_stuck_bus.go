//go:build ra4m1 || (sam && atsamd21) || (sam && atsamd51) || (sam && atsame5x)

package machine

import "device/arm"

// i2cReleaseStuckBus clocks SCL up to 9 times if SDA is held low, then sends
// a STOP condition so a target left mid-transfer releases the bus.
func i2cReleaseStuckBus(sda, scl Pin) error {
	sda.Configure(PinConfig{Mode: PinInputPullup})
	scl.Configure(PinConfig{Mode: PinInputPullup})
	i2cBitDelay()

	if sda.Get() {
		return nil
	}

	for i := 0; i < 9; i++ {
		scl.Low()
		scl.Configure(PinConfig{Mode: PinOutput})
		i2cBitDelay()
		scl.Configure(PinConfig{Mode: PinInputPullup})
		i2cBitDelay()
		if sda.Get() {
			break
		}
	}

	if !sda.Get() {
		return errI2CBusError
	}

	// Send a STOP condition (SDA rising while SCL is high).
	sda.Low()
	sda.Configure(PinConfig{Mode: PinOutput})
	i2cBitDelay()
	sda.Configure(PinConfig{Mode: PinInputPullup})
	i2cBitDelay()
	return nil
}

// i2cBitDelay waits at least 5 µs, half of a 100 kHz SCL period. Standard
// mode needs at least 4.7 µs low and 4 µs high (UM10204 rev 7, table 10).
// Each loop iteration takes at least one CPU cycle.
func i2cBitDelay() {
	n := i2cCoreFrequency() / 200_000
	for i := uint32(0); i < n; i++ {
		arm.Asm("nop")
	}
}
