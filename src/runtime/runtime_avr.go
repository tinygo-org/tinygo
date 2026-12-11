//go:build avr && !avrtiny

package runtime

import (
	"device/avr"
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
	avr.SEI()
}

// A tick is 1/32768 second, so a tick is 1e9/32768 = 1953125/64 nanoseconds.
const tickShift = 15

func ticksToNanoseconds(ticks timeUnit) int64 {
	return int64(ticks) * 1953125 >> 6
}

// nanosecondsToTicks rounds up and adds two ticks, because ticks() can be up to two ticks behind.
// The shifts multiply ns by slightly more than 2^30/1e9, so long sleeps are not too short.
func nanosecondsToTicks(ns int64) timeUnit {
	m := ns + ns>>4 + ns>>7 + ns>>9 + ns>>10 + ns>>11 + ns>>17 + ns>>18
	return timeUnit((m+1<<15-1)>>15) + 2
}

// timeOffsetSec and timeOffsetNsec are the time of the clock start after the Unix epoch.
var (
	timeOffsetSec  int64
	timeOffsetNsec int32
)

//go:linkname now time.now
func now() (sec int64, nsec int32, mono int64) {
	t := ticks()
	mono = ticksToNanoseconds(t)
	sec = int64(t>>tickShift) + timeOffsetSec
	// 1953125/64 is 30517 + 37/64. Both products fit in 32 bits.
	frac := uint32(t) & (1<<tickShift - 1)
	nsec = int32(frac*30517+frac*37>>6) + timeOffsetNsec
	if nsec >= 1e9 {
		nsec -= 1e9
		sec++
	}
	return
}

// AdjustTimeOffset adds the given offset to the built-in time offset. A
// positive value adds to the time (skipping some time), a negative value moves
// the clock into the past.
func AdjustTimeOffset(offset int64) {
	mask := interrupt.Disable()
	total := timeOffsetSec*1e9 + int64(timeOffsetNsec) + offset
	timeOffsetSec = total / 1e9
	timeOffsetNsec = int32(total % 1e9)
	if timeOffsetNsec < 0 {
		timeOffsetNsec += 1e9
		timeOffsetSec--
	}
	interrupt.Restore(mask)
}

// Sleep this number of ticks.
func sleepTicks(d timeUnit) {
	waitTill := ticks() + d
	for {
		left := waitTill - ticks()
		if left <= 0 {
			return
		}
		// Only a Timer0 overflow wakes the CPU, so poll for the last part of the sleep.
		if left > timeUnit(tickStep) {
			avr.Sleep()
		}
		if hasScheduler {
			// The interrupt may have awoken a goroutine, so bail out early.
			return
		}
	}
}

func ticks() timeUnit {
	state := interrupt.Disable()
	count := timeUnit(volatile.LoadUint64((*uint64)(unsafe.Pointer(&ticksCount))))
	n := avr.TCNT0.Get()
	if avr.TIFR0.HasBits(avr.TIFR0_TOV0) {
		// Timer0 overflowed, but its interrupt has not run yet.
		n = avr.TCNT0.Get()
		count += timeUnit(tickStep)
	}
	scale := tickScale
	interrupt.Restore(state)
	return count + timeUnit(uint32(n)*scale>>tickScaleShift)
}

func exit(code int) {
	abort()
}

func abort() {
	// Disable interrupts and go to sleep.
	// This can never be awoken except for reset, and is recognized as termination by simavr.
	avr.CLI()
	for {
		avr.Sleep()
	}
}

var ticksCount int64 // ticks of 1/32768 second at the last Timer0 overflow

// tickClock is the CPU frequency divided by 32, so that setTickStep fits in 32 bits.
func tickClock() uint32 {
	return cpuFrequency() / 32
}

const tickScaleShift = 11

// Each Timer0 overflow adds tickStep + tickRem/tickClock() ticks.
// tickFrac holds the fraction, so the clock does not drift over time.
// Each TCNT0 count is tickScale/2048 ticks. It is 0 if TCNT0 also counts down.
var (
	tickStep  uint32
	tickRem   uint32
	tickFrac  uint32
	tickScale uint32
)

func setTickStep(counts, prescaler uint32, countsDown bool) {
	t := counts * prescaler << (tickShift - 5)
	tickStep = t / tickClock()
	tickRem = t % tickClock()
	tickScale = 0
	if !countsDown {
		tickScale = prescaler << (tickShift - 5 + tickScaleShift) / tickClock()
	}
}

func initMonotonicTimer() {
	ticksCount = 0
	setTickStep(256, 64, false)

	interrupt.New(avr.IRQ_TIMER0_OVF, func(i interrupt.Interrupt) {
		ticks := volatile.LoadUint64((*uint64)(unsafe.Pointer(&ticksCount)))
		frac := tickFrac + tickRem
		if frac >= tickClock() {
			frac -= tickClock()
			ticks++
		}
		tickFrac = frac
		ticks += uint64(tickStep)
		volatile.StoreUint64((*uint64)(unsafe.Pointer(&ticksCount)), ticks)
	}).Enable()

	// initial initialization of the Timer0
	// - Mask interrupt
	avr.TIMSK0.ClearBits(avr.TIMSK0_TOIE0 | avr.TIMSK0_OCIE0A | avr.TIMSK0_OCIE0B)

	// - Write new values to TCNT2, OCR2x, and TCCR2x.
	avr.TCNT0.Set(0)
	avr.OCR0A.Set(0xff)
	// - Set mode 3
	avr.TCCR0A.Set(avr.TCCR0A_WGM00 | avr.TCCR0A_WGM01)
	// - Set prescaler 64
	avr.TCCR0B.Set(avr.TCCR0B_CS00 | avr.TCCR0B_CS01)

	// - Unmask interrupt
	avr.TIMSK0.SetBits(avr.TIMSK0_TOIE0)
}

// pauseMonotonicTimer saves the time in ticksCount before PWM changes the Timer0 rate.
// Call it with interrupts disabled, and call adjustMonotonicTimer after the change.
//
//go:linkname pauseMonotonicTimer machine.pauseMonotonicTimer
func pauseMonotonicTimer() {
	ticksCount = int64(ticks())
	tickFrac = 0
	avr.TCNT0.Set(0)
	avr.TIFR0.Set(avr.TIFR0_TOV0)
}

//go:linkname adjustMonotonicTimer machine.adjustMonotonicTimer
func adjustMonotonicTimer() {
	mask := interrupt.Disable()
	setTickStep(currentTimer0Mode())
	interrupt.Restore(mask)
}

func currentTimer0Mode() (counts, prescaler uint32, countsDown bool) {
	// This depends on clk_IO, prescaler, WGM mode, and OCR0A
	// (assuming an internal CPU clock source).
	tccr0b := avr.TCCR0B.Get()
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
		return 0, 0, true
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
	switch mode {
	case 0, 3:
		// Normal & Fast PWM (TOP = 0xFF): 256 counts per overflow.
		counts = 256
	case 1:
		// Phase Correct PWM (TOP = 0xFF): 0..255..0 is 510 counts per period.
		counts = 510
		countsDown = true
	case 7:
		// Fast PWM with TOP = OCR0A has OCR0A+1 counts per overflow.
		// Mode 2 (CTC) sets TOV0 at MAX rather than TOP (ATmega328P datasheet section 15.7.2, Table 15-8).
		counts = uint32(avr.OCR0A.Get()) + 1
	case 5:
		// Phase Correct PWM (TOP = OCR0A): 2*OCR0A counts per period.
		counts = uint32(avr.OCR0A.Get()) * 2
		countsDown = true
	default:
		counts = 1
	}

	return counts, prescaler, countsDown
}
