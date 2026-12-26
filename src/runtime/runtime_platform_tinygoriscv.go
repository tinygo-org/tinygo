//go:build baremetal && tinygo.riscv && !qemu && platformhooks

package runtime

import "device/riscv"

//export main
func main() {
	platformPreinit()
	preinit()
	run()
	exit(0)
}

func exit(code int) {
	abort()
}

func abort() {
	for {
		riscv.Asm("wfi")
	}
}
