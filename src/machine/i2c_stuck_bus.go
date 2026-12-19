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

func i2cBitDelay() {
	for i := 0; i < 100; i++ {
		arm.Asm("nop")
	}
}
