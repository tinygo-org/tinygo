//go:build esp8266

package runtime

import (
	"device"
	"device/esp"
	"device/xtensa"
	"runtime/interrupt"
	"runtime/volatile"
	"unsafe"
)

// frc1Periods counts FRC1 rollovers, one per 2^22 ticks.
var frc1Periods timeUnit

// Write to the internal control bus (using I2C?).
// Signature found here:
// https://github.com/espressif/ESP8266_RTOS_SDK/blob/14171de0/components/esp8266/include/esp8266/rom_functions.h#L54
//
//export rom_i2c_writeReg
func rom_i2c_writeReg(block, host_id, reg_add, data uint8)

//export main
func main() {
	// Clear .bss section. .data has already been loaded by the ROM bootloader.
	preinit()

	// Initialize PLL.
	// I'm not quite sure what this magic incantation means, but it does set the
	// esp8266 to the right clock speed. Without this, it is running too slow.
	rom_i2c_writeReg(103, 4, 1, 136)
	rom_i2c_writeReg(103, 4, 2, 145)

	// Initialize UART.
	initStdio()

	// Initialize timer. Bits:
	//  ENABLE:   timer enable
	//  ROLLOVER: automatically reload when hitting 0
	//  PRESCALE: divide by 256
	esp.TIMER.FRC1_CTRL.Set(
		esp.TIMER_FRC1_CTRL_TIMER_ENABLE | esp.TIMER_FRC1_CTRL_ROLLOVER | esp.TIMER_FRC1_CTRL_PRESCALE_DIVIDER_DEVIDED_BY_256<<esp.TIMER_FRC1_CTRL_PRESCALE_DIVIDER_Pos)
	esp.TIMER.FRC1_LOAD.Set(0x3fffff)  // set all 22 bits to 1
	esp.TIMER.FRC1_COUNT.Set(0x3fffff) // set all 22 bits to 1

	interruptInit()

	run()

	// Fallback: if main ever returns, hang the CPU.
	exit(0)
}

//go:extern _sbss
var _sbss [0]byte

//go:extern _ebss
var _ebss [0]byte

func preinit() {
	// Initialize .bss: zero-initialized global variables.
	ptr := unsafe.Pointer(&_sbss)
	for ptr != unsafe.Pointer(&_ebss) {
		*(*uint32)(ptr) = 0
		ptr = unsafe.Add(ptr, 4)
	}
}

//go:extern _vector_table
var _vector_table [0]uintptr

// CPU interrupt numbers, see ETS_*_INUM in rom/ets_sys.h of ESP8266_RTOS_SDK.
// No WiFi blob writes CCOMPARE0 or FRC1.
const (
	ccompareInterrupt = 6
	frc1Interrupt     = 9
)

var interruptPending volatile.Register8

func interruptInit() {
	xtensa.WriteINTENABLE(0)
	xtensa.WriteVECBASE(uintptr(unsafe.Pointer(&_vector_table)))

	// The ROM leaves PS.EXCM set. PS.UM sends level 1 interrupts to the user
	// vector.
	ps := xtensa.ReadPS()
	ps &^= 0x1f
	ps |= 0x20
	xtensa.EnableInterrupts(ps)

	interrupt.New(ccompareInterrupt, func(interrupt.Interrupt) {
		// Writing CCOMPARE0 clears the interrupt.
		writeCCOMPARE0(readCCOUNT() - 1)
	}).Enable()

	interrupt.New(frc1Interrupt, func(interrupt.Interrupt) {
		esp.TIMER.FRC1_INT.Set(1)
		frc1Periods++
	}).Enable()
	esp.DPORT.EDGE_INT_ENABLE.SetBits(esp.DPORT_EDGE_INT_ENABLE_TIMER1_EDGE_INT_ENABLE)
}

func readCCOUNT() uint32 {
	return uint32(device.AsmFull("rsr {}, CCOUNT", nil))
}

func writeCCOMPARE0(v uint32) {
	device.AsmFull("wsr {v}, CCOMPARE0", map[string]interface{}{"v": v})
}

// maxWakeTicks is 10s, well within the 53s range of CCOMPARE0 at 80MHz.
const maxWakeTicks = 10_000_000_000 / tickNanos

// wakeAfter makes CCOMPARE0 fire after at most d ticks. An early wakeup is
// harmless.
func wakeAfter(d timeUnit) {
	if d > maxWakeTicks {
		d = maxWakeTicks
	}
	// One tick is 256 CPU cycles at 80MHz.
	writeCCOMPARE0(readCCOUNT() + uint32(d)*256)
}

func ticks() timeUnit {
	// No defer: the scheduler calls ticks outside any goroutine.
	mask := interrupt.Disable()

	// FRC1 counts down from 0x3fffff and reloads. Count up instead.
	count := timeUnit(0x3fffff - esp.TIMER.FRC1_COUNT.Get())
	periods := frc1Periods

	// The rollover interrupt may be pending. A low count means the reload
	// already happened, so this period is not counted yet.
	if xtensa.ReadINTERRUPT()&(1<<frc1Interrupt) != 0 && count < 0x200000 {
		periods++
	}

	interrupt.Restore(mask)
	return periods<<22 | count
}

const tickNanos = 3200 // time.Second / (80MHz / 256)

func ticksToNanoseconds(ticks timeUnit) int64 {
	return int64(ticks) * tickNanos
}

func nanosecondsToTicks(ns int64) timeUnit {
	return timeUnit(ns / tickNanos)
}

// sleepTicks waits for the given number of ticks, or until an interrupt.
func sleepTicks(d timeUnit) {
	target := ticks() + d
	for {
		mask := interrupt.Disable()
		now := ticks()
		if now >= target || interruptPending.Get() != 0 {
			interruptPending.Set(0)
			interrupt.Restore(mask)
			return
		}
		wakeAfter(target - now)
		// waiti lowers PS.INTLEVEL to 0, so an interrupt that is already
		// pending ends it at once.
		device.Asm("waiti 0")
		interrupt.Restore(mask)
	}
}

func signalInterrupt() {
	interruptPending.Set(1)
}

// waitForEvents waits for an interrupt when no goroutine can run.
func waitForEvents() {
	mask := interrupt.Disable()
	if interruptPending.Get() == 0 {
		wakeAfter(maxWakeTicks)
		device.Asm("waiti 0")
	}
	interruptPending.Set(0)
	interrupt.Restore(mask)
	ticks()
}
