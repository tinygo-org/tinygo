//go:build (esp32 || esp32s3 || esp32c3 || esp32c5 || esp32p4 || esp8266) && !scheduler.cores

package interrupt

// Only core 0 runs Go code without the cores scheduler.
func enableOnCore0(num uintptr) {
}
