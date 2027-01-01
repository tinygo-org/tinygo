//go:build go1.28 && !baremetal && !tinygo.wasm && !nintendoswitch

package os

import "syscall"

// spawnSupportsSysGo128 reports whether sys sets none of the fields that Go 1.28 adds.
func spawnSupportsSysGo128(sys *syscall.SysProcAttr) bool {
	return !sys.NoNewPrivs && !sys.UseLandlock && sys.LandlockFD == 0 && sys.LandlockFlags == 0
}
