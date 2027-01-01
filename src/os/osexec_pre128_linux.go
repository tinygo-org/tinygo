//go:build !go1.28 && !baremetal && !tinygo.wasm && !nintendoswitch

package os

import "syscall"

func spawnSupportsSysGo128(sys *syscall.SysProcAttr) bool {
	return true
}
