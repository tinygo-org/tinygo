//go:build !tinygo.riscv && !cortexm && !cortexr && !(baremetal && (avr || xtensa) && !qemu && platformhooks) && !(linux && !baremetal && !tinygo.wasm && !nintendoswitch) && !darwin && (!wasip1 || wasip3) && !uefi

package runtime

func waitForEvents() {
	runtimeFatal("deadlocked: no event source")
}
