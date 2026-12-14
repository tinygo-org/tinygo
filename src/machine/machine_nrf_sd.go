//go:build nrf && softdevice

package machine

import (
	"device/arm"
	"device/nrf"

	"errors"
	"internal/byteorder"
)

// avoid a heap allocation in GetRNG.
var (
	bytesAvailable uint8
	buf            [4]uint8

	errNoSoftDeviceSupport = errors.New("rng: softdevice not supported on this device")
	errNotEnoughRandomData = errors.New("rng: not enough random data available")
)

// SoftDevice RNG calls, from nrf_soc.h. SOC_SVC_BASE_NOT_AVAILABLE is 0x2B on
// nRF51 (S110) and 0x2C on nRF52.
const (
	sdRandAppBytesAvailableGetNRF51 = 0x2B + 14
	sdRandAppVectorGetNRF51         = 0x2B + 15
	sdRandAppBytesAvailableGetNRF52 = 0x2C + 4
	sdRandAppVectorGetNRF52         = 0x2C + 5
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
	switch nrf.Device {
	case "nrf51":
		arm.SVCall1(sdRandAppBytesAvailableGetNRF51, &bytesAvailable)
	case "nrf52", "nrf52840", "nrf52833":
		arm.SVCall1(sdRandAppBytesAvailableGetNRF52, &bytesAvailable)
	default:
		return 0, errNoSoftDeviceSupport
	}

	if bytesAvailable < 4 {
		return 0, errNotEnoughRandomData
	}

	switch nrf.Device {
	case "nrf51":
		arm.SVCall2(sdRandAppVectorGetNRF51, &buf, 4)
	case "nrf52", "nrf52840", "nrf52833":
		arm.SVCall2(sdRandAppVectorGetNRF52, &buf, 4)
	}

	return byteorder.LEUint32(buf[:]), nil
}

// This function is defined in the runtime, but we need it too.
//
//go:linkname isSoftDeviceEnabled runtime.isSoftDeviceEnabled
func isSoftDeviceEnabled() bool
