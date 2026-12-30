//go:build xtensa && cpuload && platform.cpuload && !qemu && (scheduler.tasks || scheduler.cores)

package interrupt

import _ "unsafe"

//go:linkname cpuLoadEnterISR runtime.cpuLoadEnterISR
func cpuLoadEnterISR() (prev uint8)

//go:linkname cpuLoadSwitch runtime.cpuLoadSwitch
func cpuLoadSwitch(state uint8) (prev uint8)
