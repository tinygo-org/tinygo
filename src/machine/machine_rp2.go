//go:build rp2040 || rp2350

package machine

import (
	"device/rp2"
	"runtime/interrupt"
)

const deviceName = rp2.Device

// is48Pin notes whether the chip is RP2040 with 32 pins or RP2350 with 48 pins.
const is48Pin = len(rp2.IO_BANK0.GPIO) == 48

//go:linkname machineInit runtime.machineInit
func machineInit() {
	// Reset all peripherals to put system into a known state,
	// except for QSPI pads and the XIP IO bank, as this is fatal if running from flash
	// and the PLLs, as this is fatal if clock muxing has not been reset on this boot
	// and USB, syscfg, as this disturbs USB-to-SWD on core 1
	bits := ^uint32(initDontReset)
	rp2.ResetBlocks(bits)

	// Remove reset from peripherals which are clocked only by clkSys and
	// clkRef. Other peripherals stay in reset until we've configured clocks.
	bits = ^uint32(initUnreset)
	rp2.UnresetBlocksWait(bits)

	clocks.init()

	// Peripheral clocks should now all be running
	rp2.UnresetBlocksWait(rp2.RESETS_RESET_Msk)

	// DBGPAUSE pauses the timer when a debugger is connected. This prevents
	// sleep functions from ever returning, so disable it.
	timer.setDbgPause(false)
}

//go:linkname ticks runtime.machineTicks
func ticks() uint64 {
	return timer.timeElapsed()
}

//go:linkname lightSleep runtime.machineLightSleep
func lightSleep(ticks uint64) {
	timer.lightSleep(ticks)
}

// Peripheral interrupts must be enabled on one core only, see RP2350 datasheet
// section 3.2. Drivers with shared state use core 0, even when set up on core 1.
//
//go:linkname setInterruptCore0 runtime/interrupt.setCore0
func setInterruptCore0(irq interrupt.Interrupt, priority uint32, enable bool)

// CurrentCore returns the core number the call was made from.
func CurrentCore() int {
	return int(rp2.SIO.CPUID.Get())
}

// NumCores returns number of cores available on the device.
func NumCores() int { return 2 }

// ChipVersion returns the version of the chip. 1 is returned for B0 and B1
// chip.
func ChipVersion() uint8 {
	return uint8(rp2.SYSINFO.GetCHIP_ID_REVISION())
}

// Static assignment of DMA channels to peripherals.
// Allocating them statically is good enough for now. If lots of peripherals use
// DMA, these might need to be assigned at runtime.
const (
	spi0DMAChannel = iota
	spi1DMAChannel
)

func boolToBit(a bool) uint32 {
	if a {
		return 1
	}
	return 0
}

func isReservedI2CAddr(addr uint8) bool {
	return (addr&0x78) == 0 || (addr&0x78) == 0x78
}
