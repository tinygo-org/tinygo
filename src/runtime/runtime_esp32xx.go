//go:build esp32 || esp32s3 || esp32c3 || esp32c5 || esp32c6 || esp32h2 || esp32p4

package runtime

import (
	"device/esp"
	"unsafe"
)

// Initialize .bss: zero-initialized global variables.
// The .data section has already been loaded by the ROM bootloader.
func clearbss() {
	ptr := unsafe.Pointer(&_sbss)
	for ptr != unsafe.Pointer(&_ebss) {
		*(*uint32)(ptr) = 0
		ptr = unsafe.Add(ptr, 4)
	}
}

func initTimer() {
	// Configure timer 0 in timer group 0, for timekeeping.
	//   EN:       Enable the timer.
	//   INCREASE: Count up every tick (as opposed to counting down).
	//   DIVIDER:  16-bit prescaler. Each chip sets timerDivider.
	// Each chip sets timerConfig, because the esp32s3 SVD names the fields
	// TIMG_TCONFIG_* where the other chips use TIMG_T0CONFIG_*.
	// esp.TIMG0.T0CONFIG.Set(0 << esp.TIMG_T0CONFIG_T0_EN_Pos)
	esp.TIMG0.T[0].CONFIG.Set(timerConfig)
	// esp.TIMG0.T0CONFIG.Set(1 << esp.TIMG_T0CONFIG_T0_DIVCNT_RST_Pos)
	// esp.TIMG0.T0CONFIG.Set(esp.TIMG_T0CONFIG_T0_EN)

	// Set the timer counter value to 0.
	esp.TIMG0.T[0].LOADLO.Set(0)
	esp.TIMG0.T[0].LOADHI.Set(0)
	esp.TIMG0.T[0].LOAD.Set(0) // value doesn't matter.
}

func ticks() timeUnit {
	// A latch from the other core between the LO and HI reads would mix two
	// captures, so the latch and the reads are done under lockTicks.
	mask := lockTicks()
	// Latch the counter into LO and HI with bit 31 and wait for it to clear.
	// Request the timer latch the counter into HI/LO. Wait for the copy to finish.
	esp.TIMG0.T[0].UPDATE.Set(esp.TIMG_T_UPDATE_UPDATE)
	for esp.TIMG0.T[0].UPDATE.Get()&esp.TIMG_T_UPDATE_UPDATE != 0 {
	}
	// Then read the two 32-bit parts of the timer.
	t := timeUnit(uint64(esp.TIMG0.T[0].LO.Get()) | uint64(esp.TIMG0.T[0].HI.Get())<<32)
	unlockTicks(mask)
	return t
}

func nanosecondsToTicks(ns int64) timeUnit {
	// Calculate the number of ticks from the number of nanoseconds. Each chip
	// sets nsPerTick.
	return timeUnit(ns / nsPerTick)
}

func ticksToNanoseconds(ticks timeUnit) int64 {
	// See nanosecondsToTicks.
	return int64(ticks) * nsPerTick
}
