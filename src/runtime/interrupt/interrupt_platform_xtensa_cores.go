//go:build xtensa && platformhooks && scheduler.cores

package interrupt

import _ "unsafe"

//go:linkname currentCPU runtime.platformCurrentCPU
func currentCPU() uint32
