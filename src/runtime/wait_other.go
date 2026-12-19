//go:build !tinygo.riscv && !cortexm && !esp8266_wifi && !(linux && !baremetal && !tinygo.wasm && !nintendoswitch) && !darwin && (!wasip1 || wasip3) && !uefi

package runtime

func waitForEvents() {
	runtimeFatal("deadlocked: no event source")
}
