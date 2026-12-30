//go:build baremetal && cortexm && !qemu && platformhooks

package runtime

import "device/arm"

//export Reset_Handler
func main() {
	platformPreinit()
	preinit()
	run()
	exit(0)
}

func waitForEvents() {
	arm.WFE()
}
