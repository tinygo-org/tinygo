//go:build esp32 && machine.psram

package machine

import "errors"

var errPinUsedByPSRAM = errors.New("machine: pin is used by PSRAM")

//go:linkname runtimePSRAMPin runtime.psramPinUsed
func runtimePSRAMPin(pin uint32) bool

// psramPin reports whether p is a PSRAM data, clock or select pin while PSRAM
// is on. The pins depend on the chip package, see src/runtime/psram_esp32.go.
func psramPin(p Pin) bool {
	start, _ := runtimePSRAM() // not PSRAM(), which is also nil when .psram uses all of it
	return start != 0 && runtimePSRAMPin(uint32(p))
}
