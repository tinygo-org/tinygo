//go:build rp2350

package deepsleep

import (
	"device/arm"
	"device/rp"
	"machine"
	"runtime/interrupt"
	"runtime/volatile"
	"time"
	"unsafe"
)

// RetainedCount is the number of retained registers, POWMAN SCRATCH0 to
// SCRATCH7. The bootrom uses BOOT0 to BOOT3, RP2350 datasheet section 5.2.3.
const RetainedCount = 8

const (
	// POWMAN writes need this in the upper half, RP2350 datasheet section 6.4.
	powmanPassword = 0x5AFE_0000

	pwrupCount = 4
)

var (
	sleepTime time.Duration
	wakePins  [pwrupCount]machine.Pin
	wakeLevel [pwrupCount]bool
	wakeCount int
)

// WakeAfter sets the timer to wake the chip d after Sleep is called. Zero
// turns the timer off. The timer counts milliseconds.
func WakeAfter(d time.Duration) error {
	if d < 0 {
		return ErrDuration
	}
	sleepTime = d
	return nil
}

// WakeOnPin wakes the chip when pin is at level. Any GPIO can wake the chip,
// up to 4 pins, each with its own level.
func WakeOnPin(pin machine.Pin, level bool) error {
	if pin >= 48 {
		return ErrPin
	}
	i := 0
	for i < wakeCount && wakePins[i] != pin {
		i++
	}
	if i == pwrupCount {
		return ErrPin
	}
	if i == wakeCount {
		wakeCount++
	}
	wakePins[i] = pin
	wakeLevel[i] = level

	mode := machine.PinInputPullup
	if level {
		mode = machine.PinInputPulldown
	}
	pin.Configure(machine.PinConfig{Mode: mode})
	return nil
}

// Sleep powers the chip down until a wake source fires. The wake is a reset.
// Sleep does not return, if a wake source is already active it resets.
func Sleep() error {
	p := rp.POWMAN

	powmanClear(&p.TIMER, rp.POWMAN_TIMER_ALARM_ENAB|rp.POWMAN_TIMER_PWRUP_ON_ALARM)
	if sleepTime > 0 {
		// Run the timer from the measured LPOSC, pico-sdk powman.c
		// powman_timer_set_1khz_tick_source_lposc_with_hz. USE_LPOSC clears the count.
		hz := lposcHz()
		powmanWrite(&p.LPOSC_FREQ_KHZ_INT, hz/1000)
		powmanWrite(&p.LPOSC_FREQ_KHZ_FRAC, hz%1000*65536/1000)
		const lposcRunning = rp.POWMAN_TIMER_RUN | rp.POWMAN_TIMER_USING_LPOSC
		if p.TIMER.Get()&lposcRunning != lposcRunning {
			powmanSet(&p.TIMER, rp.POWMAN_TIMER_USE_LPOSC|rp.POWMAN_TIMER_RUN)
		}
		// pico-sdk powman.c powman_enable_alarm_wakeup_at_ms.
		target := timerMs() + uint64((sleepTime+time.Millisecond-1)/time.Millisecond)
		powmanWrite(&p.ALARM_TIME_15TO0, uint32(target))
		powmanWrite(&p.ALARM_TIME_31TO16, uint32(target>>16))
		powmanWrite(&p.ALARM_TIME_47TO32, uint32(target>>32))
		powmanWrite(&p.ALARM_TIME_63TO48, uint32(target>>48))
		powmanClear(&p.TIMER, rp.POWMAN_TIMER_ALARM)
		powmanSet(&p.TIMER, rp.POWMAN_TIMER_ALARM_ENAB|rp.POWMAN_TIMER_PWRUP_ON_ALARM)
	}

	// pico-sdk powman.c powman_enable_gpio_wakeup, level mode.
	for i := 0; i < pwrupCount; i++ {
		reg := pwrupReg(i)
		powmanClear(reg, rp.POWMAN_PWRUP0_ENABLE)
		if i >= wakeCount {
			continue
		}
		v := uint32(wakePins[i]) << rp.POWMAN_PWRUP0_SOURCE_Pos
		if wakeLevel[i] {
			v |= rp.POWMAN_PWRUP0_DIRECTION_HIGH_RISING << rp.POWMAN_PWRUP0_DIRECTION_Pos
		}
		powmanWrite(reg, v)
		powmanClear(reg, rp.POWMAN_PWRUP0_STATUS)
		powmanSet(reg, rp.POWMAN_PWRUP0_ENABLE)

		// Latch the pad before the power down so its pull stays on, RP2350
		// datasheet section 9.7.
		padCtrl(wakePins[i]).SetBits(rp.PADS_BANK0_GPIO0_ISO)
	}

	// All domains off in sleep, switched core and XIP cache on at wake. The SRAM
	// stays off in both, pico-sdk powman.c powman_configure_wakeup_state.
	powmanSet(&p.SEQ_CFG, rp.POWMAN_SEQ_CFG_HW_PWRUP_SRAM0|rp.POWMAN_SEQ_CFG_HW_PWRUP_SRAM1)

	// Boot from flash on wake and do not let a debugger block the power down,
	// pico-examples powman_example.c powman_example_off.
	for i := 0; i < 4; i++ {
		(*volatile.Register32)(unsafe.Add(unsafe.Pointer(&p.BOOT0), i*4)).Set(0)
	}
	powmanSet(&p.DBG_PWRCFG, rp.POWMAN_DBG_PWRCFG_IGNORE)

	interrupt.Disable()

	// pico-sdk powman.c powman_set_power_state with all domains off.
	powmanClear(&p.STATE, rp.POWMAN_STATE_REQ_IGNORED)
	powmanWrite(&p.STATE, 0xF<<rp.POWMAN_STATE_REQ_Pos)
	if !p.STATE.HasBits(rp.POWMAN_STATE_REQ_IGNORED | rp.POWMAN_STATE_BAD_SW_REQ) {
		for i := 0; i < 100 && !p.STATE.HasBits(rp.POWMAN_STATE_WAITING); i++ {
		}
		for p.STATE.HasBits(rp.POWMAN_STATE_WAITING) {
			arm.Asm("wfi")
		}
	}

	machine.CPUReset()
	return nil
}

// ReadRetained returns retained register i.
func ReadRetained(i int) uint32 {
	return scratch(i).Get()
}

// WriteRetained sets retained register i. The value survives deep sleep and
// reset, not power on.
func WriteRetained(i int, value uint32) {
	scratch(i).Set(value)
}

func scratch(i int) *volatile.Register32 {
	if uint(i) >= RetainedCount {
		panic("deepsleep: retained register out of range")
	}
	return (*volatile.Register32)(unsafe.Add(unsafe.Pointer(&rp.POWMAN.SCRATCH0), i*4))
}

func padCtrl(pin machine.Pin) *volatile.Register32 {
	return (*volatile.Register32)(unsafe.Add(unsafe.Pointer(&rp.PADS_BANK0.GPIO0), int(pin)*4))
}

func pwrupReg(i int) *volatile.Register32 {
	return (*volatile.Register32)(unsafe.Add(unsafe.Pointer(&rp.POWMAN.PWRUP0), i*4))
}

// lposcHz measures the LPOSC, which is only about 32 kHz. Counting clk_sys too
// cancels the clk_ref frequency, pico-sdk clocks.c frequency_count_raw.
func lposcHz() uint32 {
	lp := frequencyCount(rp.CLOCKS_FC0_SRC_FC0_SRC_LPOSC_CLKSRC)
	sys := frequencyCount(rp.CLOCKS_FC0_SRC_FC0_SRC_CLK_SYS)
	return uint32(uint64(lp) * uint64(machine.CPUFrequency()) / uint64(sys))
}

func frequencyCount(src uint32) uint32 {
	c := rp.CLOCKS
	c.FC0_REF_KHZ.Set(12_000)
	c.FC0_INTERVAL.Set(15)
	c.FC0_MIN_KHZ.Set(0)
	c.FC0_MAX_KHZ.Set(0x1FF_FFFF)
	c.FC0_SRC.Set(src)
	for !c.FC0_STATUS.HasBits(rp.CLOCKS_FC0_STATUS_DONE) {
	}
	return c.FC0_RESULT.Get()
}

// timerMs reads the POWMAN timer, pico-sdk powman.c powman_timer_get_ms.
func timerMs() uint64 {
	p := rp.POWMAN
	hi := p.READ_TIME_UPPER.Get()
	for {
		lo := p.READ_TIME_LOWER.Get()
		next := p.READ_TIME_UPPER.Get()
		if next == hi {
			return uint64(hi)<<32 | uint64(lo)
		}
		hi = next
	}
}

// POWMAN has atomic set and clear aliases at +0x2000 and +0x3000, RP2350
// datasheet section 2.1.3.
func powmanWrite(reg *volatile.Register32, v uint32) {
	reg.Set(powmanPassword | v&0xFFFF)
}

func powmanSet(reg *volatile.Register32, bits uint32) {
	(*volatile.Register32)(unsafe.Add(unsafe.Pointer(reg), 0x2000)).Set(powmanPassword | bits)
}

func powmanClear(reg *volatile.Register32, bits uint32) {
	(*volatile.Register32)(unsafe.Add(unsafe.Pointer(reg), 0x3000)).Set(powmanPassword | bits)
}
