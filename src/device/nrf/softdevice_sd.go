//go:build nrf && softdevice

package nrf

// This is a global variable to avoid a heap allocation in IsSoftDeviceEnabled.
var softdeviceEnabled uint8

// IsSoftDeviceEnabled returns true if the SoftDevice is enabled.
func IsSoftDeviceEnabled() bool {
	sdSoftDeviceIsEnabled(&softdeviceEnabled)
	return softdeviceEnabled != 0
}
