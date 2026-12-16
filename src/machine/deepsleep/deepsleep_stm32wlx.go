//go:build stm32wlx

package deepsleep

import (
	"device/arm"
	"device/stm32"
	"machine"
	"runtime/interrupt"
	"runtime/volatile"
	"time"
	"unsafe"
)

// RetainedCount is the number of retained registers, TAMP BKP0R to BKP19R,
// RM0461 section 31.6.10.
const RetainedCount = 20

const (
	lseHz = 32768

	// The wake-up timer counts at RTCCLK/16 or at 1 Hz, RM0461 section 30.3.8.
	fastHz  = lseHz / 16
	maxFast = 1 << 16
	maxSlow = 1 << 17

	lseTimeout = 3 * time.Second
)

// Wake-up pins, DS13105 Table 20.
var wakePins = [3]machine.Pin{machine.PA0, machine.PC13, machine.PB3}

var (
	timerOn  bool
	wutSel   uint32
	wut      uint32
	wakeMask uint32
	wakeLow  uint32
)

// WakeAfter sets the RTC wake-up timer to wake the chip d after Sleep is
// called. Zero turns the timer off. Up to 32 s it counts in steps of about
// 0.5 ms, above that in seconds, up to about 36 hours. Longer values are cut
// to that. It returns ErrTimer if the 32.768 kHz crystal does not start.
func WakeAfter(d time.Duration) error {
	if d < 0 {
		return ErrDuration
	}
	if d == 0 {
		timerOn = false
		return nil
	}
	if !startRTC() {
		return ErrTimer
	}
	if ticks := durationTicks(d, fastHz); ticks <= maxFast {
		wutSel = stm32.RTC_CR_WUCKSEL_Div16
		wut = uint32(max(ticks, 1) - 1)
	} else {
		ticks := min(durationTicks(d, 1), maxSlow)
		wutSel = stm32.RTC_CR_WUCKSEL_ClockSpare
		if ticks > maxFast {
			wutSel = stm32.RTC_CR_WUCKSEL_ClockSpareWithOffset
			ticks -= maxFast
		}
		wut = uint32(ticks - 1)
	}
	timerOn = true
	return nil
}

// startRTC runs the RTC from the LSE crystal. The RTC clock can only be
// chosen once per backup domain reset, RM0461 section 6.4.30.
func startRTC() bool {
	stm32.RCC.APB1ENR1.SetBits(stm32.RCC_APB1ENR1_RTCAPBEN)
	enableBackupWrite()
	bdcr := &stm32.RCC.BDCR
	sel := (bdcr.Get() & stm32.RCC_BDCR_RTCSEL_Msk) >> stm32.RCC_BDCR_RTCSEL_Pos
	if sel != stm32.RCC_BDCR_RTCSEL_NoClock && sel != stm32.RCC_BDCR_RTCSEL_LSE {
		return false
	}
	if !bdcr.HasBits(stm32.RCC_BDCR_LSERDY) {
		bdcr.SetBits(stm32.RCC_BDCR_LSEON)
		start := time.Now()
		for !bdcr.HasBits(stm32.RCC_BDCR_LSERDY) {
			if time.Since(start) > lseTimeout {
				return false
			}
		}
	}
	bdcr.ReplaceBits(stm32.RCC_BDCR_RTCSEL_LSE, stm32.RCC_BDCR_RTCSEL_Msk>>stm32.RCC_BDCR_RTCSEL_Pos, stm32.RCC_BDCR_RTCSEL_Pos)
	bdcr.SetBits(stm32.RCC_BDCR_RTCEN)
	return true
}

func enableBackupWrite() {
	stm32.PWR.CR1.SetBits(stm32.PWR_CR1_DBP)
	for !stm32.PWR.CR1.HasBits(stm32.PWR_CR1_DBP) {
	}
}

// WakeOnPin wakes the chip when pin goes to level. Only the wake-up pins
// PA0, PC13 and PB3 can wake the chip, each with its own level. The pin
// must change to level after Sleep is called.
func WakeOnPin(pin machine.Pin, level bool) error {
	i := 0
	for i < len(wakePins) && wakePins[i] != pin {
		i++
	}
	if i == len(wakePins) {
		return ErrPin
	}
	bit := uint32(1) << i
	wakeMask |= bit
	mode := machine.PinInputPulldown
	if level {
		wakeLow &^= bit
	} else {
		wakeLow |= bit
		mode = machine.PinInputPullup
	}
	pin.Configure(machine.PinConfig{Mode: mode})
	return nil
}

// Sleep puts the chip in Standby until a wake source fires, which resets it,
// RM0461 section 5.4.10. Sleep does not return.
func Sleep() error {
	interrupt.Disable()

	// A pending interrupt keeps the chip out of Standby, RM0461 Table 46.
	for i := range arm.NVIC.ICER {
		arm.NVIC.ICER[i].Set(0xffff_ffff)
		arm.NVIC.ICPR[i].Set(0xffff_ffff)
	}

	setWakePins()
	setTimer()

	stm32.PWR.SCR.Set(stm32.PWR_SCR_CWUF1 | stm32.PWR_SCR_CWUF2 | stm32.PWR_SCR_CWUF3 | stm32.PWR_SCR_CWRFBUSYF)
	stm32.PWR.CR1.ReplaceBits(stm32.PWR_CR1_LPMS_Standby, stm32.PWR_CR1_LPMS_Msk, 0)
	arm.SCB.SCR.SetBits(arm.SCB_SCR_SLEEPDEEP)
	for {
		arm.Asm("dsb")
		arm.Asm("wfi")
	}
}

// setWakePins sets the edge and Standby pull of each wake-up pin, RM0461
// sections 5.5.3, 5.5.4 and 5.5.9 to 5.5.14.
func setWakePins() {
	pwr := stm32.PWR
	pwr.CR4.ReplaceBits(wakeLow, 0b111, 0)
	for i, pin := range wakePins {
		bit := uint32(1) << i
		if wakeMask&bit == 0 {
			continue
		}
		up, down := pullRegs(pin)
		pinBit := uint32(1) << (pin % 16)
		if wakeLow&bit != 0 {
			up.SetBits(pinBit)
			down.ClearBits(pinBit)
		} else {
			down.SetBits(pinBit)
			up.ClearBits(pinBit)
		}
	}
	pwr.CR3.SetBits(stm32.PWR_CR3_APC)
	pwr.CR3.ReplaceBits(wakeMask, 0b111, 0)
}

func pullRegs(pin machine.Pin) (up, down *volatile.Register32) {
	switch pin / 16 {
	case 0:
		return &stm32.PWR.PUCRA, &stm32.PWR.PDCRA
	case 1:
		return &stm32.PWR.PUCRB, &stm32.PWR.PDCRB
	default:
		return &stm32.PWR.PUCRC, &stm32.PWR.PDCRC
	}
}

// setTimer starts the wake-up timer, or stops it as it keeps running after a
// wake, RM0461 section 30.3.8.
func setTimer() {
	if !timerOn && !stm32.RCC.BDCR.HasBits(stm32.RCC_BDCR_RTCEN) {
		return
	}
	stm32.RCC.APB1ENR1.SetBits(stm32.RCC_APB1ENR1_RTCAPBEN)
	enableBackupWrite()
	rtc := stm32.RTC

	// Unlock key, RM0461 section 30.6.8.
	rtc.WPR.Set(0xCA)
	rtc.WPR.Set(0x53)
	rtc.CR.ClearBits(stm32.RTC_CR_WUTE | stm32.RTC_CR_WUTIE)
	if timerOn {
		for !rtc.ICSR.HasBits(stm32.RTC_ICSR_WUTWF) {
		}
		rtc.WUTR.Set(wut)
		rtc.CR.ReplaceBits(wutSel, stm32.RTC_CR_WUCKSEL_Msk, 0)
		rtc.CR.SetBits(stm32.RTC_CR_WUTIE | stm32.RTC_CR_WUTE)
	}
	rtc.SCR.Set(stm32.RTC_SCR_CWUTF)
	rtc.WPR.Set(0xFF)
}

func backupRegs() *[RetainedCount]volatile.Register32 {
	return (*[RetainedCount]volatile.Register32)(unsafe.Pointer(&stm32.TAMP.BKP0R))
}

// ReadRetained returns retained register i.
func ReadRetained(i int) uint32 {
	stm32.RCC.APB1ENR1.SetBits(stm32.RCC_APB1ENR1_RTCAPBEN)
	return backupRegs()[i].Get()
}

// WriteRetained sets retained register i. The value survives deep sleep and
// reset, not power on.
func WriteRetained(i int, value uint32) {
	stm32.RCC.APB1ENR1.SetBits(stm32.RCC_APB1ENR1_RTCAPBEN)
	enableBackupWrite()
	backupRegs()[i].Set(value)
}
