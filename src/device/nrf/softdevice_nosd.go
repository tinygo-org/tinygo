//go:build nrf && !softdevice

package nrf

// IsSoftDeviceEnabled returns false, this target has no SoftDevice.
func IsSoftDeviceEnabled() bool {
	return false
}
