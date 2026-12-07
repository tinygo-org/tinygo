//go:build esp32 || esp32c3 || esp32c6 || esp32s3

package machine

//export software_reset
func cpuReset()
