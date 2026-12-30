//go:build (esp32 || esp32s3 || esp32c3 || esp8266 || (xtensa && platformhooks)) && !scheduler.cores

package interrupt

// Only core 0 runs Go code without the cores scheduler.
func currentCPU() uint32 {
	return 0
}
