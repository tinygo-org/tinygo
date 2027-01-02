//go:build machine.psram

package runtime

import (
	"runtime/volatile"
	"unsafe"
)

var (
	psramReady      uint8
	psramInitFailed uint8
	psramInitErr    string
)

//go:extern _spsram
var _spsram [0]byte

//go:extern _epsram
var _epsram [0]byte

//go:extern _psram_start
var _psram_start [0]byte

//go:extern _psram_end
var _psram_end [0]byte

// startPSRAM runs the PSRAM driver, which maps the __psram_size bytes the
// target declares. Without .psram variables a failure only leaves
// machine.PSRAM nil, otherwise checkPSRAM stops the program.
func startPSRAM() {
	err := initPSRAM()
	if err == "" {
		err = zeroInitPSRAM()
	}
	if err == "" {
		volatile.StoreUint8(&psramReady, 1)
		return
	}
	if heapStart >= uintptr(unsafe.Pointer(&_psram_start)) && heapStart < uintptr(unsafe.Pointer(&_psram_end)) {
		// The heap lives in PSRAM but PSRAM failed to start. Stop here,
		// before the heap is initialized in unmapped memory.
		psramFailed(err)
	}
	if uintptr(unsafe.Pointer(&_epsram)) == uintptr(unsafe.Pointer(&_spsram)) {
		return
	}
	psramInitErr = err
	volatile.StoreUint8(&psramInitFailed, 1)
}

// checkPSRAM reports a startPSRAM failure once the serial port is up.
// The volatile load stops interp from folding it before startPSRAM runs.
func checkPSRAM() {
	if volatile.LoadUint8(&psramInitFailed) != 0 {
		psramFailed(psramInitErr)
	}
}

// machinePSRAM returns the PSRAM left after the .psram section, for machine.PSRAM.
// It is 0 when the GC heap covers the PSRAM window, see targets/esp32s3.ld.
func machinePSRAM() (uintptr, int) {
	if volatile.LoadUint8(&psramReady) == 0 {
		return 0, 0
	}
	if heapStart >= uintptr(unsafe.Pointer(&_psram_start)) && heapStart < uintptr(unsafe.Pointer(&_psram_end)) {
		return 0, 0
	}
	start := uintptr(unsafe.Pointer(&_epsram))
	return start, int(uintptr(unsafe.Pointer(&_psram_end)) - start)
}

// psramDeclaredSize returns the __psram_size bytes that the target declares.
func psramDeclaredSize() uintptr {
	return uintptr(unsafe.Pointer(&_psram_end)) - uintptr(unsafe.Pointer(&_psram_start))
}

// checkPSRAMSize returns an error if the chip has fewer bytes than the target declares.
func checkPSRAMSize(chip uintptr) string {
	if chip < psramDeclaredSize() {
		return "the chip is smaller than __psram_size"
	}
	return ""
}

// zeroInitPSRAM tests the first word and clears .psram BSS after mapping.
func zeroInitPSRAM() string {
	spsram := uintptr(unsafe.Pointer(&_spsram))
	epsram := uintptr(unsafe.Pointer(&_epsram))
	if epsram <= spsram {
		return ""
	}

	words := unsafe.Slice((*uint32)(unsafe.Pointer(&_spsram)), (epsram-spsram)/4)

	// Volatile accesses keep the optimizer from removing the readback checks.
	volatile.StoreUint32(&words[0], 0x5A5A5A5A)
	if volatile.LoadUint32(&words[0]) != 0x5A5A5A5A {
		return "read back test failed"
	}
	volatile.StoreUint32(&words[0], 0)
	if volatile.LoadUint32(&words[0]) != 0 {
		return "read back test failed"
	}

	clear(words[1:])
	return ""
}
