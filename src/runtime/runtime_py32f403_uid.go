//go:build py32f403xx

package runtime

import "machine"

func initDeviceID() {
	machine.DeviceID()
}
