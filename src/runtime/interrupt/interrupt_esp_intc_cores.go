//go:build (esp32 || esp32s3) && scheduler.cores

package interrupt

import "device/esp"

func currentCPU() uint32 {
	return esp.CurrentCPU()
}
