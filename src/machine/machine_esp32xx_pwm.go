//go:build esp32 || esp32c3 || esp32c5 || esp32c6 || esp32s3

// PWM on ESP32 chips uses the LEDC peripheral. LEDC means "LED Control", but it
// works for any PWM job, not only LEDs.
//
// A timer sets the frequency. Channels hang off a timer. Every channel on the
// same timer shares that frequency, but each channel has its own duty. The
// signal reaches a pin through the GPIO matrix, using signal number
// SigOutBase + channel.
//
// This file holds the part that is the same on every chip. These functions are
// different per chip and live in other files:
//
//	enableClock   turn the LEDC hardware on and pick its clock
//	setTimerConf  program one timer
//	chanOp        set up a channel or change its duty
//	chanDisable   stop a channel from driving its pin
//
// The order of setup is the one ESP-IDF uses: configure the timer, then the
// channel, then write the duty and tell the hardware to use it. See
// https://docs.espressif.com/projects/esp-idf/en/latest/esp32/api-reference/peripherals/ledc.html

package machine

import (
	"device/esp"
	"errors"
)

const ledcApbClock = 80_000000

const ledcDutyFracBits = 4 // DUTY register has 4 fractional bits; write value<<4

const ledcDividerFracBits = 8 // Clock divider register = actual_divider * 256

var (
	errPWMNoChannel      = errors.New("pwm: no free channel")
	errPWMPeriodTooShort = errors.New("pwm: period too short")
)

// ledcStarted is true once the LEDC block has come out of reset. The reset
// clears every timer and channel, so it must happen only once.
var ledcStarted bool

type LEDCPWM struct {
	SigOutBase  uint32 // GPIO matrix signal index for channel 0 (e.g. 73 on S3, 45 on C3)
	NumChannels uint8
	timerNum    uint8 // 0–3: which LEDC timer (frequency) this PWM uses
	dutyRes     uint8
	configured  bool
}

// The timers share one set of channels, so this table is for the whole
// peripheral. A table in LEDCPWM would give channel 0 to every timer.
var ledcChannels [8]struct {
	pin   Pin
	timer uint8
	inUse bool
}

type ledcChanOp uint8

const (
	ledcChanOpInit    ledcChanOp = iota // initial per-channel setup (timer, enable, HPOINT, DUTY, CONF1)
	ledcChanOpSetDuty                   // write the duty and make the hardware use it
)

func (pwm *LEDCPWM) Configure(config PWMConfig) error {
	// Turn the LEDC hardware on and pick its clock source. The registers have
	// different names on each chip, so this lives in the per-chip file.
	pwm.enableClock()

	dutyRes, divReg, err := ledcTiming(config.Period, 0)
	if err != nil {
		return err
	}

	// Program the selected timer with the resolution and the divider. How the
	// new values take effect differs per chip, so setTimerConf does that part.
	pwm.setTimerConf(dutyRes, divReg)

	pwm.dutyRes = dutyRes
	pwm.configured = true

	// Free the channels of this timer only. The other timers keep theirs.
	// Each one must also stop driving its pin, because the table alone does
	// not stop the hardware.
	for i := range ledcChannels {
		if ledcChannels[i].inUse && ledcChannels[i].timer == pwm.timerNum {
			chanDisable(uint8(i))
			ledcChannels[i].pin = NoPin
			ledcChannels[i].inUse = false
		}
	}
	return nil
}

// ledcTiming returns the duty resolution and divider for a period. It keeps
// keepRes when that resolution can still reach the period.
func ledcTiming(period uint64, keepRes uint8) (uint8, uint32, error) {
	if period == 0 {
		period = 1_000_000
	}
	freq := uint64(1e9) / period
	if freq == 0 {
		// A period above one second cannot be reached, and it would make the
		// divider below a division by zero.
		return 0, 0, ErrPWMPeriodTooLong
	}
	// 1 duty bit and a divider of 1 give the highest frequency, 40 MHz.
	if freq > ledcApbClock/2 {
		return 0, 0, errPWMPeriodTooShort
	}
	if keepRes != 0 && freq<<keepRes <= ledcApbClock {
		divReg := uint32((ledcApbClock << ledcDividerFracBits) / (freq << keepRes))
		if divReg >= 1<<ledcDividerFracBits && divReg <= 0x3ffff {
			return keepRes, divReg, nil
		}
	}
	dutyRes := uint8(10)
	switch {
	case freq < 100:
		dutyRes = 14
	case freq < 1000:
		dutyRes = 12
	case freq > 100_000:
		dutyRes = 8
	}
	// One period is 2^dutyRes ticks of APB_CLK, so use fewer bits when that
	// does not fit. See ESP32 TRM v5.8 section 28.2.2 Timers.
	for dutyRes > 1 && freq<<dutyRes > ledcApbClock {
		dutyRes--
	}

	// divReg is the divider times 256. Keep the fraction bits, like ESP-IDF.
	divReg := uint32((ledcApbClock << ledcDividerFracBits) / (freq << dutyRes))
	if divReg < 1<<ledcDividerFracBits {
		divReg = 1 << ledcDividerFracBits
	}
	if divReg > 0x3ffff {
		return 0, 0, ErrPWMPeriodTooLong
	}
	return dutyRes, divReg, nil
}

// SetPeriod changes the period of this timer and keeps its channels. Top stays
// the same when possible. If Top changes, call Set again.
func (pwm *LEDCPWM) SetPeriod(period uint64) error {
	if !pwm.configured {
		return pwm.Configure(PWMConfig{Period: period})
	}
	dutyRes, divReg, err := ledcTiming(period, pwm.dutyRes)
	if err != nil {
		return err
	}
	pwm.setTimerConf(dutyRes, divReg)
	pwm.dutyRes = dutyRes
	return nil
}

func (pwm *LEDCPWM) Channel(pin Pin) (uint8, error) {
	if !pwm.configured {
		return 0, errors.New("pwm: not configured")
	}
	if pin == NoPin {
		return 0, ErrInvalidOutputPin
	}
	var ch uint8
	for ch = 0; ch < pwm.NumChannels; ch++ {
		if !ledcChannels[ch].inUse {
			break
		}
	}
	if ch >= pwm.NumChannels {
		return 0, errPWMNoChannel
	}

	ledcChannels[ch].pin = pin
	ledcChannels[ch].timer = pwm.timerNum
	ledcChannels[ch].inUse = true
	signal := pwm.SigOutBase + uint32(ch)
	pin.configure(PinConfig{Mode: PinOutput}, signal) // GPIO matrix: pin <- LEDC_LS_SIG_OUTn
	pwm.chanOp(ch, ledcChanOpInit, 0)
	return ch, nil
}

func (pwm *LEDCPWM) Set(channel uint8, value uint32) {
	if !pwm.owns(channel) {
		return
	}
	top := uint32(1<<pwm.dutyRes) - 1
	if value >= top {
		// A period is 2^dutyRes ticks, so only a duty of 2^dutyRes stays high.
		value = top + 1
	}
	dutyVal := value << ledcDutyFracBits
	pwm.chanOp(channel, ledcChanOpSetDuty, dutyVal)
}

func (pwm *LEDCPWM) Top() uint32 {
	if !pwm.configured {
		return 0
	}
	return uint32(1<<pwm.dutyRes) - 1
}

// SetInverting inverts the output of a channel.
//
// LEDC has no invert bit. IDLE_LV only sets the pin level when SIG_OUT_EN is 0,
// so it cannot invert a running signal. The GPIO matrix does it instead, with
// INV_SEL in the FUNCn_OUT_SEL_CFG register of the pin.
//
// Call this after Channel. Pin.configure writes the whole register, so it
// clears INV_SEL.
func (pwm *LEDCPWM) SetInverting(channel uint8, inverting bool) {
	if !pwm.owns(channel) {
		return
	}
	reg := ledcChannels[channel].pin.outFunc()
	if inverting {
		reg.SetBits(esp.GPIO_FUNC_OUT_SEL_CFG_INV_SEL)
	} else {
		reg.ClearBits(esp.GPIO_FUNC_OUT_SEL_CFG_INV_SEL)
	}
}

// owns reports whether this timer holds the channel. The channels are shared,
// so a number on its own does not say which timer programmed it.
func (pwm *LEDCPWM) owns(channel uint8) bool {
	return channel < pwm.NumChannels &&
		ledcChannels[channel].inUse &&
		ledcChannels[channel].timer == pwm.timerNum
}
