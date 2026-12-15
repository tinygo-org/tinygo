//go:build nrf && softdevice

package machine

import (
	"device/arm"
	"errors"
	"internal/byteorder"
)

// avoid a heap allocation in GetRNG.
var (
	bytesAvailable uint8
	buf            [4]uint8

	errNotEnoughRandomData = errors.New("rng: not enough random data available")
)

// GetRNG returns 32 bits of non-deterministic random data based on internal thermal noise.
// According to Nordic's documentation, the random output is suitable for cryptographic purposes.
func GetRNG() (ret uint32, err error) {
	// First check whether the SoftDevice is enabled.
	// sd_rand_application_bytes_available_get cannot be called when the SoftDevice is not enabled.
	if !isSoftDeviceEnabled() {
		return getRNG()
	}

	// call into the SoftDevice to get random data bytes available
	arm.SVCall1(sdRandAppBytesAvailableGet, &bytesAvailable)

	if bytesAvailable < 4 {
		return 0, errNotEnoughRandomData
	}

	arm.SVCall2(sdRandAppVectorGet, &buf, 4)

	return byteorder.LEUint32(buf[:]), nil
}

// This function is defined in the runtime, but we need it too.
//
//go:linkname isSoftDeviceEnabled runtime.isSoftDeviceEnabled
func isSoftDeviceEnabled() bool
