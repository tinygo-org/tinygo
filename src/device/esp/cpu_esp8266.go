//go:build esp8266

package esp

// CurrentCPU returns 0. The ESP8266 has one core.
func CurrentCPU() uint32 {
	return 0
}
