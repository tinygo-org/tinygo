//go:build avr && !avrtiny

package runtime

import (
	"device/avr"
	"machine"
	"runtime/interrupt"
	"runtime/volatile"
	"unsafe"
)

const BOARD = "arduino"

// Watchdog timer periods. These can be off by a large margin (hence the jump
// between 64ms and 125ms which is not an exact double), so don't rely on this
// for accurate time keeping.
const (
	WDT_PERIOD_16MS = iota
	WDT_PERIOD_32MS
	WDT_PERIOD_64MS
	WDT_PERIOD_125MS
	WDT_PERIOD_250MS
	WDT_PERIOD_500MS
	WDT_PERIOD_1S
	WDT_PERIOD_2S
)

const timerRecalibrateInterval = 6e7 // 1 minute

var nextTimerRecalibrate timeUnit

//go:extern _sbss
var _sbss [0]byte

//go:extern _ebss
var _ebss [0]byte

//export main
func main() {
	preinit()
	initHardware()
	run()
	exit(0)
}

func preinit() {
	// Initialize .bss: zero-initialized global variables.
	ptr := unsafe.Pointer(&_sbss)
	for ptr != unsafe.Pointer(&_ebss) {
		*(*uint8)(ptr) = 0
		ptr = unsafe.Add(ptr, 1)
	}
}

func initHardware() {
	initUSB()
	initStdio()
	initMonotonicTimer()
	nextTimerRecalibrate = ticks() + timerRecalibrateInterval

	// Enable interrupts after initialization.
	avr.Asm("sei")
}

func ticksToNanoseconds(ticks timeUnit) int64 {
	return int64(ticks)
}

func nanosecondsToTicks(ns int64) timeUnit {
	return timeUnit(ns)
}

// Sleep this number of ticks of nanoseconds.
func sleepTicks(d timeUnit) {
	waitTill := ticks() + d
	tickNs := timeUnit(nanosecondsInTick)
	for {
		now := ticks()
		if waitTill <= now {
			// done waiting
			return
		}
		if nanosecondsPerCount == 0 || waitTill-now >= tickNs {
			// wait for interrupt
			avr.Asm("sleep")
			if hasScheduler {
				// The interrupt may have awoken a goroutine, so bail out early.
				return
			}
		}
	}
}

func ticks() (ticksReturn timeUnit) {
	state := interrupt.Disable()
	t := volatile.LoadUint64((*uint64)(unsafe.Pointer(&ticksCount)))
	cnt := avr.TCNT0.Get()
	if avr.TIFR0.HasBits(avr.TIFR0_TOV0) && cnt < timerTop {
		// Overflow happened while interrupts were disabled (or before ISR ran).
		t += uint64(nanosecondsInTick)
	}
	t += uint64(uint32(cnt) * nanosecondsPerCount)
	interrupt.Restore(state)
	return timeUnit(t)
}

func exit(code int) {
	abort()
}

func abort() {
	// Disable interrupts and go to sleep.
	// This can never be awoken except for reset, and is recognized as termination by simavr.
	avr.Asm("cli")
	for {
		avr.Asm("sleep")
	}
}

var ticksCount int64 // nanoseconds since start
// Timer0 overflows every 256*64 CPU cycles (1024 us at 16 MHz).
var nanosecondsInTick int64 = 256 * 64 * 1e9 / int64(machine.CPUFrequency())
var nanosecondsPerCount uint32 = uint32(64 * 1e9 / int64(machine.CPUFrequency()))
var timerTop uint8 = 0xff

func initMonotonicTimer() {
	ticksCount = 0

	interrupt.New(avr.IRQ_TIMER0_OVF, func(i interrupt.Interrupt) {
		// use volatile
		ticks := volatile.LoadUint64((*uint64)(unsafe.Pointer(&ticksCount)))
		ticks += uint64(nanosecondsInTick)
		volatile.StoreUint64((*uint64)(unsafe.Pointer(&ticksCount)), ticks)
	}).Enable()

	// initial initialization of the Timer0
	// - Mask interrupt
	avr.TIMSK0.ClearBits(avr.TIMSK0_TOIE0 | avr.TIMSK0_OCIE0A | avr.TIMSK0_OCIE0B)

	// - Write new values to TCNT0, OCR0A, TCCR0A, and TCCR0B.
	avr.TCNT0.Set(0)
	avr.OCR0A.Set(0xff)
	// - Set mode 3
	avr.TCCR0A.Set(avr.TCCR0A_WGM00 | avr.TCCR0A_WGM01)
	// - Set prescaler 64
	avr.TCCR0B.Set(avr.TCCR0B_CS01 | avr.TCCR0B_CS00)

	nanosecondsInTick = 256 * 64 * 1e9 / int64(machine.CPUFrequency())
	nanosecondsPerCount = uint32(64 * 1e9 / int64(machine.CPUFrequency()))
	timerTop = 0xff

	// - Unmask interrupt
	avr.TIMSK0.SetBits(avr.TIMSK0_TOIE0)
}

//go:linkname adjustMonotonicTimer machine.adjustMonotonicTimer
func adjustMonotonicTimer() {
	// AVR has no 64-bit store, so assign with interrupts off.
	mask := interrupt.Disable()
	nanosecondsInTick, nanosecondsPerCount, timerTop = currentTimerTiming()
	interrupt.Restore(mask)
}

func currentTimerTiming() (tickNs int64, countNs uint32, top uint8) {
	// This depends on clk_IO, prescaler, WGM mode, and OCR0A
	// (assuming an internal CPU clock source).
	tccr0b := avr.TCCR0B.Get()
	var prescaler int64
	switch tccr0b & 0x7 {
	case 1:
		prescaler = 1
	case 2:
		prescaler = 8
	case 3:
		prescaler = 64
	case 4:
		prescaler = 256
	case 5:
		prescaler = 1024
	default:
		return 0, 0, 0xff
	}

	// WGM0[1:0] are bits 1:0 of TCCR0A; WGM02 is bit 3 of TCCR0B.
	mode := (avr.TCCR0A.Get() & 0x3) | ((tccr0b & 0x8) >> 1)

	/*
	 Mode WGM02 WGM01 WGM00 Timer/Counter       TOP  Update of  TOV Flag
	                        Mode of Operation        OCRx at    Set on
	 0    0     0     0     Normal              0xFF Immediate  MAX
	 1    0     0     1     PWM, Phase Correct  0xFF TOP        BOTTOM
	 2    0     1     0     CTC                 OCRA Immediate  MAX
	 3    0     1     1     Fast PWM            0xFF BOTTOM     MAX
	 5    1     0     1     PWM, Phase Correct  OCRA TOP        BOTTOM
	 7    1     1     1     Fast PWM            OCRA BOTTOM     TOP
	*/
	var counts int64
	top = 0xff
	switch mode {
	case 0, 3:
		// Normal & Fast PWM (TOP = 0xFF): 256 counts per overflow.
		counts = 256
		countNs = uint32(prescaler * 1e9 / int64(machine.CPUFrequency()))
	case 1:
		// Phase Correct PWM (TOP = 0xFF): 0..255..0 is 510 counts per period.
		// Down-counting prevents monotonic TCNT0 interpolation.
		counts = 510
	case 7:
		// Fast PWM with TOP = OCR0A has OCR0A+1 counts per overflow.
		// Mode 2 (CTC) sets TOV0 at MAX rather than TOP (ATmega328P datasheet section 15.7.2, Table 15-8).
		top = avr.OCR0A.Get()
		counts = int64(top) + 1
		countNs = uint32(prescaler * 1e9 / int64(machine.CPUFrequency()))
	case 5:
		// Phase Correct PWM (TOP = OCR0A): 2*OCR0A counts per period.
		counts = int64(avr.OCR0A.Get()) * 2
	default:
		counts = 1
	}

	return counts * prescaler * 1e9 / int64(machine.CPUFrequency()), countNs, top
}
