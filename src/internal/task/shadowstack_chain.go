//go:build tinygo.shadowstack

package task

import "unsafe"

//go:linkname swapShadowChain runtime.swapShadowChain
func swapShadowChain(dst *unsafe.Pointer)

type shadowData struct {
	chain unsafe.Pointer
}

func (sd *shadowData) swap() {
	swapShadowChain(&sd.chain)
}
