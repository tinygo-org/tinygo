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

// Serial over USB needs the heap, which is not ready in initHardware.
func init() {
	initStdio()
}

func initHardware() {
	initUSB()
	initMonotonicTimer()
	nextTimerRecalibrate = ticks() + timerRecalibrateInterval

	// Enable interrupts after initialization.
	avr.SEI()
}

// A tick is 64 CPU cycles, which is 4 µs at 16 MHz.
const cyclesPerTick = 64

func ticksToNanoseconds(ticks timeUnit) int64 {
	const cycleNanoseconds = cyclesPerTick * 1e9
	whole := cycleNanoseconds / int64(cpuFrequency())
	// frac is not zero at frequencies such as 12 MHz and 16.5 MHz.
	frac := cycleNanoseconds % int64(cpuFrequency()) << 16 / int64(cpuFrequency())
	return int64(ticks)*whole + int64(ticks)*frac>>16
}

// nanosecondsToTicks adds two ticks, because the division and ticks() both round down.
func nanosecondsToTicks(ns int64) timeUnit {
	// Limit ns to 9 years so that the multiplication does not overflow.
	ns = min(ns, 1<<58)
	// A tick is 128000 ns divided by the CPU frequency in units of 500 kHz.
	x := uint64(ns) * uint64(cpuFrequency()/500000) >> 7
	// Divide by 1000 with shifts, because a 64-bit division uses more flash and stack.
	bits := uint8(64)
	if x>>32 == 0 {
		x <<= 32
		bits = 32
	}
	var rem uint16
	for ; bits != 0; bits-- {
		rem <<= 1
		if int64(x) < 0 {
			rem |= 1
		}
		x <<= 1
		if rem >= 1000 {
			rem -= 1000
			x |= 1
		}
	}
	return timeUnit(x) + 2
}

// The wall clock second wallSec started when the monotonic clock was wallStart.
var (
	wallSec   int64
	wallStart int64
)

//go:linkname now time.now
func now() (sec int64, nsec int32, mono int64) {
	// An interrupt that calls now can move wallStart past an earlier tick count.
	mask := interrupt.Disable()
	t := ticks()
	sec, start := wallSec, wallStart
	interrupt.Restore(mask)
	mono = ticksToNanoseconds(t)
	rem := mono - start
	if rem >= 1e9 {
		// Divide by 1e9 with shifts. The 64-bit division helpers need too much stack.
		step, n := int64(1e9), uint32(1)
		for step <= rem>>1 {
			step <<= 1
			n <<= 1
		}
		var secs uint32
		for n > 0 {
			if rem >= step {
				rem -= step
				secs += n
			}
			step >>= 1
			n >>= 1
		}
		sec += int64(secs)
		mask = interrupt.Disable()
		wallSec, wallStart = sec, mono-rem
		interrupt.Restore(mask)
	}
	return sec, int32(rem), mono
}

// AdjustTimeOffset adds the given offset to the built-in time offset. A
// positive value adds to the time (skipping some time), a negative value moves
// the clock into the past.
func AdjustTimeOffset(offset int64) {
	sec, rem := offset/1e9, offset%1e9
	if rem < 0 {
		rem += 1e9
		sec--
	}
	mask := interrupt.Disable()
	wallSec += sec
	wallStart -= rem
	interrupt.Restore(mask)
}

// Sleep this number of ticks.
func sleepTicks(d timeUnit) {
	waitTill := ticks() + d
	for {
		left := waitTill - ticks()
		if left <= 0 {
			// done waiting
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
	// use volatile since ticksCount can be changed when running on multi-core boards.
	count := timeUnit(volatile.LoadUint64((*uint64)(unsafe.Pointer(&ticksCount))))
	n := avr.TCNT0.Get()
	if avr.TIFR0.HasBits(avr.TIFR0_TOV0) {
		// Timer0 overflowed, but its interrupt has not run yet.
		n = avr.TCNT0.Get()
		count += timeUnit(tickStep)
	}
	prescaler := tickPrescaler
	interrupt.Restore(state)
	return count + timeUnit(uint32(n)*prescaler/cyclesPerTick)
}

func exit(code int) {
	abort()
}

var ticksCount int64 // ticks at the last Timer0 overflow

// Each Timer0 overflow adds tickStep ticks. Each TCNT0 count is tickPrescaler cycles.
// tickPrescaler is 0 if TCNT0 also counts down.
var (
	tickStep      uint32 = 256
	tickPrescaler uint32 = 64
)

func initMonotonicTimer() {
	ticksCount = 0

	interrupt.New(avr.IRQ_TIMER0_OVF, func(i interrupt.Interrupt) {
		ticks := volatile.LoadUint64((*uint64)(unsafe.Pointer(&ticksCount)))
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
	avr.TCNT0.Set(0)
	avr.TIFR0.Set(avr.TIFR0_TOV0)
}

//go:linkname adjustMonotonicTimer machine.adjustMonotonicTimer
func adjustMonotonicTimer() {
	// AVR has no 64-bit store, so assign with interrupts off.
	mask := interrupt.Disable()
	counts, prescaler, countsDown := currentTimer0Mode()
	tickStep = counts * prescaler / cyclesPerTick
	tickPrescaler = prescaler
	if countsDown {
		tickPrescaler = 0
	}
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
