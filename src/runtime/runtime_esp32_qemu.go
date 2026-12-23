//go:build esp32 && qemu

package runtime

import (
	"device"
	"device/esp"
)

func exit(code int) {
	qemuExit(code)
}

func abort() {
	qemuExit(1)
}

func qemuExit(code int) {
	esp.QEMUExit(code)
	for {
		device.Asm("waiti 0")
	}
}
