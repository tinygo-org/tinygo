//go:build rp2040 || rp2350

package cdc

import _ "unsafe"

//go:linkname scheduleBootloader machine.scheduleBootloader
func scheduleBootloader()

//go:linkname cancelBootloader machine.cancelBootloader
func cancelBootloader()
