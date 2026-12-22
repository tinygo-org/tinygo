//go:build sam && (atsamd21 || atsamd51 || atsame5x)

package cdc

import _ "unsafe"

//go:linkname scheduleBootloader machine.scheduleBootloader
func scheduleBootloader()

//go:linkname cancelBootloader machine.cancelBootloader
func cancelBootloader()
