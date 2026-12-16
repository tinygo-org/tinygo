//go:build (esp32 || esp32s3 || esp32p4) && scheduler.cores

package interrupt

import _ "unsafe"

//go:linkname enableOnCore0 runtime.enableInterruptOnCore0
func enableOnCore0(num uintptr)
