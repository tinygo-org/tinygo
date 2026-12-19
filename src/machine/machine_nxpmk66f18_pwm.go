//go:build nxp && mk66f18

package machine

import (
	"device/nxp"
	"runtime/volatile"
	"unsafe"
)

// Default period of about 490 Hz, as for Arduino analogWrite.
const ftmDefaultPeriod = 2_040_816

// FTM is a FlexTimer used for edge-aligned PWM.
type FTM struct {
	Bus      *nxp.FTM_Type
	SCGC     *volatile.Register32
	SCGCMask uint32
	index    uint8
	top      uint32
}

var (
	FTM0 = &FTM{Bus: nxp.FTM0, SCGC: &nxp.SIM.SCGC6, SCGCMask: nxp.SIM_SCGC6_FTM0, index: 0}
	FTM1 = &FTM{Bus: nxp.FTM1, SCGC: &nxp.SIM.SCGC6, SCGCMask: nxp.SIM_SCGC6_FTM1, index: 1}
	FTM2 = &FTM{Bus: nxp.FTM2, SCGC: &nxp.SIM.SCGC6, SCGCMask: nxp.SIM_SCGC6_FTM2, index: 2}
	FTM3 = &FTM{Bus: nxp.FTM3, SCGC: &nxp.SIM.SCGC3, SCGCMask: nxp.SIM_SCGC3_FTM3, index: 3}
)

// ftmPin returns the FTM index, channel and pin mux of a pin.
// K66 reference manual, Signal Multiplexing chapter, pinout table.
func ftmPin(p Pin) (index, channel uint8, mux uint32, ok bool) {
	switch p {
	case PC01, PC02, PC03, PC04:
		return 0, uint8(p - PC01), 4, true
	case PD04, PD05, PD06, PD07:
		return 0, uint8(p-PD04) + 4, 4, true
	case PA12, PA13:
		return 1, uint8(p - PA12), 3, true
	case PB18, PB19:
		return 2, uint8(p - PB18), 3, true
	case PD00, PD01, PD02, PD03:
		return 3, uint8(p - PD00), 4, true
	case PC08, PC09, PC10, PC11:
		return 3, uint8(p-PC08) + 4, 3, true
	}
	return 0, 0, 0, false
}

// Configure enables the timer and starts it with the given period.
func (f *FTM) Configure(config PWMConfig) error {
	f.SCGC.SetBits(f.SCGCMask)
	f.Bus.SC.Set(0)
	f.top = 0
	period := config.Period
	if period == 0 {
		period = ftmDefaultPeriod
	}
	return f.SetPeriod(period)
}

// SetPeriod updates the period of this timer in nanoseconds. Duty cycles are
// scaled to keep their ratio. A prescaler change restarts the counter.
func (f *FTM) SetPeriod(period uint64) error {
	// CnV is 16 bits wide, so Top() must not be higher than 0xffff.
	ticks := period * uint64(BusFrequency()/1000) / 1_000_000
	ps := uint32(0)
	for ticks>>ps > 0xffff {
		ps++
	}
	if ps > 7 {
		return ErrPWMPeriodTooLong
	}
	top := uint32(ticks >> ps)
	if top < 2 {
		top = 2
	}

	if old := f.top; old != 0 {
		for ch := uint8(0); ch < 8; ch++ {
			cv := f.cv(ch)
			cv.Set(uint32(uint64(cv.Get()) * uint64(top) / uint64(old)))
		}
	}
	f.top = top

	sc := 1<<nxp.FTM_SC_CLKS_Pos | ps<<nxp.FTM_SC_PS_Pos
	if f.Bus.SC.Get()&(nxp.FTM_SC_CLKS_Msk|nxp.FTM_SC_PS_Msk) != sc {
		f.Bus.SC.Set(0)
		f.Bus.MOD.Set(top - 1)
		f.Bus.CNT.Set(0)
		f.Bus.SC.Set(sc)
	} else {
		f.Bus.MOD.Set(top - 1)
	}
	return nil
}

// Top returns the value that gives a 100% duty cycle.
func (f *FTM) Top() uint32 {
	return f.top
}

// Channel configures pin as a PWM output and returns its channel.
func (f *FTM) Channel(pin Pin) (uint8, error) {
	index, channel, mux, ok := ftmPin(pin)
	if !ok || index != f.index {
		return 0, ErrInvalidOutputPin
	}
	f.csc(channel).Set(nxp.FTM_CSC_MSB | nxp.FTM_CSC_ELSB)
	pin.Control().Set(mux<<nxp.PORT_PCR0_MUX_Pos | nxp.PORT_PCR0_DSE)
	return channel, nil
}

// SetInverting inverts the output of a channel.
func (f *FTM) SetInverting(channel uint8, inverting bool) {
	if channel > 7 {
		return
	}
	if inverting {
		f.csc(channel).Set(nxp.FTM_CSC_MSB | nxp.FTM_CSC_ELSA)
	} else {
		f.csc(channel).Set(nxp.FTM_CSC_MSB | nxp.FTM_CSC_ELSB)
	}
}

// Set sets the duty cycle of a channel. A value of Top() or more gives 100%.
func (f *FTM) Set(channel uint8, value uint32) {
	if channel > 7 {
		return
	}
	if value > f.top {
		value = f.top
	}
	f.cv(channel).Set(value)
}

// CnSC and CnV are 8 bytes apart for each channel.
func (f *FTM) csc(channel uint8) *volatile.Register32 {
	return (*volatile.Register32)(unsafe.Add(unsafe.Pointer(&f.Bus.C0SC), 8*uintptr(channel)))
}

func (f *FTM) cv(channel uint8) *volatile.Register32 {
	return (*volatile.Register32)(unsafe.Add(unsafe.Pointer(&f.Bus.C0V), 8*uintptr(channel)))
}
