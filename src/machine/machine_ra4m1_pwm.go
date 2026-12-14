//go:build ra4m1

package machine

import (
	"device/renesas"
	"unsafe"
)

// GPT modules run from PCLKD, set to 48 MHz in runtime_ra4m1.go.
const gptClockFrequency = 48_000_000

// PSEL value for the GPT pin function (R01UH0887 tables 19.6 to 19.13).
const pselGPT uint32 = 0x03

// GTIOA and GTIOB settings for saw-wave PWM. Bit 4 is the initial level,
// bits 3:2 the level at cycle end and bits 1:0 the level at compare match.
const (
	gtioHighCycleEnd = 0x19
	gtioLowCycleEnd  = 0x06
)

// GTUDDTYC OADTY and OBDTY values (R01UH0887 section 22.3.6).
const (
	gptDutyNormal = 0b00
	gptDuty0      = 0b10
	gptDuty100    = 0b11
)

// Default period of about 490 Hz, matching Arduino STANDARD_PWM_FREQ_HZ.
const pwmDefaultPeriod = 2_040_816

type pwmGroup struct {
	reg       *renesas.GPT320_Type
	mstpMask  uint32
	index     uint8
	is32Bit   bool
	top       uint32
	duty      [2]uint32
	inverting [2]bool
}

var (
	gpt0 = pwmGroup{reg: renesas.GPT320, mstpMask: renesas.MSTP_MSTPCRD_MSTPD5_Msk, index: 0, is32Bit: true}
	gpt1 = pwmGroup{reg: renesas.GPT321, mstpMask: renesas.MSTP_MSTPCRD_MSTPD5_Msk, index: 1, is32Bit: true}
	gpt2 = pwmGroup{reg: (*renesas.GPT320_Type)(unsafe.Pointer(renesas.GPT162)), mstpMask: renesas.MSTP_MSTPCRD_MSTPD6_Msk, index: 2}
	gpt3 = pwmGroup{reg: (*renesas.GPT320_Type)(unsafe.Pointer(renesas.GPT163)), mstpMask: renesas.MSTP_MSTPCRD_MSTPD6_Msk, index: 3}
	gpt4 = pwmGroup{reg: (*renesas.GPT320_Type)(unsafe.Pointer(renesas.GPT164)), mstpMask: renesas.MSTP_MSTPCRD_MSTPD6_Msk, index: 4}
	gpt5 = pwmGroup{reg: (*renesas.GPT320_Type)(unsafe.Pointer(renesas.GPT165)), mstpMask: renesas.MSTP_MSTPCRD_MSTPD6_Msk, index: 5}
	gpt6 = pwmGroup{reg: (*renesas.GPT320_Type)(unsafe.Pointer(renesas.GPT166)), mstpMask: renesas.MSTP_MSTPCRD_MSTPD6_Msk, index: 6}
	gpt7 = pwmGroup{reg: (*renesas.GPT320_Type)(unsafe.Pointer(renesas.GPT167)), mstpMask: renesas.MSTP_MSTPCRD_MSTPD6_Msk, index: 7}
)

// PWM0 and PWM1 are 32-bit timers, PWM2 to PWM7 are 16-bit timers.
var (
	PWM0 = &gpt0
	PWM1 = &gpt1
	PWM2 = &gpt2
	PWM3 = &gpt3
	PWM4 = &gpt4
	PWM5 = &gpt5
	PWM6 = &gpt6
	PWM7 = &gpt7
)

// gptPin returns the GPT index and channel (0 for GTIOCxA, 1 for GTIOCxB) of
// a pin. See ArduinoCore-renesas 1.6.0 variants/UNOWIFIR4/pinmux.inc.
// P3_00, P1_08 (SWD), P5_00 and P4_08 (board control) are left out.
func gptPin(p Pin) (index uint8, channel uint8, ok bool) {
	switch p {
	case P1_07, P2_13:
		return 0, 0, true
	case P1_06, P2_12:
		return 0, 1, true
	case P1_05, P1_09:
		return 1, 0, true
	case P1_04, P1_10:
		return 1, 1, true
	case P1_03, P1_13:
		return 2, 0, true
	case P1_02, P5_01:
		return 2, 1, true
	case P1_11:
		return 3, 0, true
	case P1_12, P5_02:
		return 3, 1, true
	case P2_05, P3_02:
		return 4, 0, true
	case P2_04, P3_01:
		return 4, 1, true
	case P1_01, P4_09:
		return 5, 0, true
	case P1_00:
		return 5, 1, true
	case P4_00, P4_11:
		return 6, 0, true
	case P4_01, P4_10:
		return 6, 1, true
	case P3_04:
		return 7, 0, true
	case P3_03:
		return 7, 1, true
	}
	return 0, 0, false
}

// Configure enables and starts the timer. The bootloader may leave the timer
// running as a PWM output, so it is stopped and reset first.
func (pwm *pwmGroup) Configure(config PWMConfig) error {
	renesas.MSTP.MSTPCRD.ClearBits(pwm.mstpMask)

	reg := pwm.reg
	reg.GTWP.Set(0xA500)
	reg.GTCR.Set(0)
	reg.GTSSR.Set(0)
	reg.GTPSR.Set(0)
	reg.GTCSR.Set(0)
	reg.GTUPSR.Set(0)
	reg.GTDNSR.Set(0)
	reg.GTIOR.Set(0)
	reg.GTCNT.Set(0)

	// UD alone only applies at the next overflow, so force it with UDF.
	// See FSP r_gpt.c gpt_hw_startup and R01UH0887 section 22.2.13.
	reg.GTUDDTYC.Set(renesas.GPT320_GTUDDTYC_UD_Msk | renesas.GPT320_GTUDDTYC_UDF_Msk)
	reg.GTUDDTYC.Set(renesas.GPT320_GTUDDTYC_UD_Msk)

	reg.GTBER.Set(1<<renesas.GPT320_GTBER_CCRA_Pos |
		1<<renesas.GPT320_GTBER_CCRB_Pos |
		1<<renesas.GPT320_GTBER_PR_Pos)

	pwm.top = 0
	pwm.duty = [2]uint32{}
	pwm.inverting = [2]bool{}

	period := config.Period
	if period == 0 {
		period = pwmDefaultPeriod
	}
	if err := pwm.SetPeriod(period); err != nil {
		return err
	}

	pwm.start()
	return nil
}

// SetPeriod updates the period of this timer in nanoseconds. Duty cycles are
// scaled to keep their ratio. If a different prescaler is needed while
// running, the counter is restarted, which glitches both channels.
func (pwm *pwmGroup) SetPeriod(period uint64) error {
	maxTop := uint64(0x10000)
	if pwm.is32Bit {
		maxTop = 0xFFFFFFFF
	}
	maxPeriod := maxTop * 1024 * 1000 / (gptClockFrequency / 1_000_000)
	if period > maxPeriod {
		return ErrPWMPeriodTooLong
	}

	ticks := period * (gptClockFrequency / 1_000_000) / 1000
	tpcs := uint32(0)
	for ticks>>(2*tpcs) > maxTop {
		tpcs++
	}
	top := uint32(ticks >> (2 * tpcs))
	if top < 1 {
		top = 1
	}

	oldTop := pwm.top
	if oldTop != 0 {
		for ch := range pwm.duty {
			pwm.duty[ch] = uint32(uint64(pwm.duty[ch]) * uint64(top) / uint64(oldTop))
		}
	}
	pwm.top = top

	reg := pwm.reg
	running := pwm.running()
	oldTPCS := (reg.GTCR.Get() & renesas.GPT320_GTCR_TPCS_Msk) >> renesas.GPT320_GTCR_TPCS_Pos
	if running && oldTPCS != tpcs {
		reg.GTCR.ClearBits(renesas.GPT320_GTCR_CST_Msk)
		running = false
		defer pwm.start()
	}

	if running {
		reg.GTPBR.Set(top - 1)
	} else {
		reg.GTCR.ReplaceBits(tpcs, renesas.GPT320_GTCR_TPCS_Msk>>renesas.GPT320_GTCR_TPCS_Pos, renesas.GPT320_GTCR_TPCS_Pos)
		reg.GTPBR.Set(top - 1)
		reg.GTPR.Set(top - 1)
		reg.GTCNT.Set(0)
	}
	pwm.apply(0)
	pwm.apply(1)
	return nil
}

// Top returns the value that gives a 100% duty cycle.
func (pwm *pwmGroup) Top() uint32 {
	return pwm.top
}

// Channel configures pin as a PWM output and returns its channel. Channel 0
// is GTIOCxA and channel 1 is GTIOCxB.
func (pwm *pwmGroup) Channel(pin Pin) (uint8, error) {
	index, channel, ok := gptPin(pin)
	if !ok || index != pwm.index {
		return 0, ErrInvalidOutputPin
	}
	pwm.setOutput(channel, true)
	configurePeripheralPin(pin, pselGPT, 0)
	return channel, nil
}

// SetInverting inverts the output of a channel.
func (pwm *pwmGroup) SetInverting(channel uint8, inverting bool) {
	if channel > 1 {
		return
	}
	pwm.inverting[channel] = inverting
	pwm.setOutput(channel, false)
	pwm.apply(channel)
}

// Set sets the duty cycle of a channel. A value of Top() or more gives 100%.
func (pwm *pwmGroup) Set(channel uint8, value uint32) {
	if channel > 1 {
		return
	}
	if value > pwm.top {
		value = pwm.top
	}
	pwm.duty[channel] = value
	pwm.apply(channel)
}

// Get returns the duty cycle of a channel.
func (pwm *pwmGroup) Get(channel uint8) uint32 {
	if channel > 1 {
		return 0
	}
	return pwm.duty[channel]
}

// Enable starts or stops the counter.
func (pwm *pwmGroup) Enable(enable bool) {
	if enable {
		pwm.start()
	} else {
		pwm.reg.GTCR.ClearBits(renesas.GPT320_GTCR_CST_Msk)
	}
}

func (pwm *pwmGroup) running() bool {
	return pwm.reg.GTCR.HasBits(renesas.GPT320_GTCR_CST_Msk)
}

// start runs the counter. GTSSR is cleared, so GTSTR cannot start it.
func (pwm *pwmGroup) start() {
	pwm.reg.GTCR.SetBits(renesas.GPT320_GTCR_CST_Msk)
	pwm.reg.GTUDDTYC.ClearBits(renesas.GPT320_GTUDDTYC_OADTYF_Msk | renesas.GPT320_GTUDDTYC_OBDTYF_Msk)
}

func (pwm *pwmGroup) setOutput(channel uint8, enable bool) {
	gtio := uint32(gtioHighCycleEnd)
	dflt := uint32(0)
	if pwm.inverting[channel] {
		gtio = gtioLowCycleEnd
		dflt = renesas.GPT320_GTIOR_OADFLT_Msk
	}
	value := dflt | gtio
	mask := uint32(0x0000FFFF &^ renesas.GPT320_GTIOR_OAE_Msk)
	if enable {
		value |= renesas.GPT320_GTIOR_OAE_Msk
		mask = 0x0000FFFF
	}
	if channel == 0 {
		pwm.reg.GTIOR.ReplaceBits(value, mask, 0)
	} else {
		pwm.reg.GTIOR.ReplaceBits(value, mask, 16)
	}
}

// apply writes the duty cycle of a channel to the timer.
func (pwm *pwmGroup) apply(channel uint8) {
	reg := pwm.reg
	value := pwm.duty[channel]
	running := pwm.running()

	duty := uint32(gptDutyNormal)
	switch {
	case value == 0:
		duty = gptDuty0
	case value >= pwm.top:
		duty = gptDuty100
	}
	if duty != gptDutyNormal && pwm.inverting[channel] {
		duty ^= 1
	}

	if duty == gptDutyNormal {
		// The output changes one count after compare match with buffer
		// operation. See FSP r_gpt.c gpt_calculate_duty_cycle.
		compare := value - 1
		if channel == 0 {
			reg.GTCCRC.Set(compare)
			if !running {
				reg.GTCCRA.Set(compare)
			}
		} else {
			reg.GTCCRE.Set(compare)
			if !running {
				reg.GTCCRB.Set(compare)
			}
		}
	}

	// A duty change made while stopped only applies at the first overflow
	// unless the F bit is set (R01UH0887 section 22.3.6).
	field := duty << renesas.GPT320_GTUDDTYC_OADTY_Pos
	if !running && duty != gptDutyNormal {
		field |= renesas.GPT320_GTUDDTYC_OADTYF_Msk
	}
	mask := uint32(renesas.GPT320_GTUDDTYC_OADTY_Msk |
		renesas.GPT320_GTUDDTYC_OADTYF_Msk |
		renesas.GPT320_GTUDDTYC_OADTYR_Msk)
	if channel == 1 {
		shift := renesas.GPT320_GTUDDTYC_OBDTY_Pos - renesas.GPT320_GTUDDTYC_OADTY_Pos
		field <<= shift
		mask <<= shift
	}
	reg.GTUDDTYC.ReplaceBits(field, mask, 0)
}
