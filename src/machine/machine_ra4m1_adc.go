//go:build ra4m1

package machine

import (
	"device/renesas"
	"runtime/volatile"
	"unsafe"
)

// ADCLK is PCLKC, which runtime_ra4m1.go sets to 48 MHz.
const adcClockMHz = 48

// The temperature sensor and internal reference need at least 5 us of sampling.
// RA4M1 User's Manual r01uh0887ej0110, section 35.2.14, note 2.
const adcExtendedSampleStates = 255

// PCLKB:PCLKC is 1:2, so sampling needs more than 6 states (section 35.2.14).
const adcMinSampleStates = 7

// Table 48.43 assumes 0.3 kOhm sources. 2 us also settles the R4 AVCC divider.
const adcDefaultSampleStates = 2 * adcClockMHz

var adcResultBits uint8 = 14

// InitADC enables the ADC140 module.
func InitADC() {
	renesas.MSTP.MSTPCRD.ClearBits(renesas.MSTP_MSTPCRD_MSTPD16_Msk)
	renesas.ADC140.ADSSTRT.Set(adcExtendedSampleStates)
	renesas.ADC140.ADSSTRO.Set(adcExtendedSampleStates)
	renesas.ADC140.ADCER.ReplaceBits(renesas.ADC140_ADCER_ADPRC_11, renesas.ADC140_ADCER_ADPRC_Msk>>renesas.ADC140_ADCER_ADPRC_Pos, renesas.ADC140_ADCER_ADPRC_Pos)
}

// Configure sets the pin to analog input. Resolution (12 or 14 bits) and Samples
// (2, 4, or 16 at 12 bits) apply to all pins, and the reference is AVCC0.
func (a ADC) Configure(config ADCConfig) error {
	ch, ok := a.channel()
	if !ok {
		return ErrInvalidInputPin
	}

	enableWritingPmnPFS()
	configureGPIO(a.Pin, renesas.PFS_P000PFS_ASEL_Msk)
	disableWritingPmnPFS()

	adc := renesas.ADC140
	prc := uint16(renesas.ADC140_ADCER_ADPRC_11)
	bits := uint8(14)
	if config.Resolution != 0 && config.Resolution <= 12 {
		prc = renesas.ADC140_ADCER_ADPRC_00
		bits = 12
	}
	adc.ADCER.ReplaceBits(prc, renesas.ADC140_ADCER_ADPRC_Msk>>renesas.ADC140_ADCER_ADPRC_Pos, renesas.ADC140_ADCER_ADPRC_Pos)

	var adadc uint8
	switch {
	case config.Samples >= 16 && bits == 12:
		// 16 added 12-bit conversions give a 16-bit sum.
		adadc = renesas.ADC140_ADADC_ADC_101
		bits = 16
	case config.Samples >= 4:
		adadc = renesas.ADC140_ADADC_AVEE_Msk | renesas.ADC140_ADADC_ADC_011
	case config.Samples >= 2:
		adadc = renesas.ADC140_ADADC_AVEE_Msk | renesas.ADC140_ADADC_ADC_001
	}
	adc.ADADC.Set(adadc)
	adcResultBits = bits

	states := uint32(adcDefaultSampleStates)
	if config.SampleTime != 0 {
		states = config.SampleTime * adcClockMHz
		if states > 255 {
			states = 255
		}
	}
	if states < adcMinSampleStates {
		states = adcMinSampleStates
	}
	sampleStateReg(ch).Set(uint8(states))
	return nil
}

// Get returns the current value of an ADC pin, in the range 0..0xffff.
func (a ADC) Get() uint16 {
	ch, ok := a.channel()
	if !ok {
		return 0
	}
	adc := renesas.ADC140
	mask := uint32(1) << ch
	adc.ADEXICR.Set(0)
	adc.ADANSA0.Set(uint16(mask))
	adc.ADANSA1.Set(uint16(mask >> 16))
	adc.ADADS0.Set(uint16(mask))
	adc.ADADS1.Set(uint16(mask >> 16))
	startADC()
	v := (*volatile.Register16)(unsafe.Add(unsafe.Pointer(&adc.ADDR0), 2*int(ch))).Get()
	return v << (16 - adcResultBits)
}

// ReadTemperature returns the die temperature in milli-celsius, using the 1.43 V
// internal reference (1.36 to 1.50 V) for AVCC0. See RA4M1 manual 37.3.1 and 48.7.
func ReadTemperature() int32 {
	if renesas.MSTP.MSTPCRD.HasBits(renesas.MSTP_MSTPCRD_MSTPD16_Msk) {
		InitADC()
	}
	adc := renesas.ADC140
	adc.ADANSA0.Set(0)
	adc.ADANSA1.Set(0)
	adc.ADEXICR.Set(renesas.ADC140_ADEXICR_TSSA_Msk)
	startADC()
	ts := int64(adc.ADTSDR.Get())
	adc.ADEXICR.Set(renesas.ADC140_ADEXICR_OCSA_Msk)
	startADC()
	ref := int64(adc.ADOCDR.Get())
	adc.ADEXICR.Set(0)
	if ref == 0 {
		return 0
	}

	// CAL125 is the 12-bit reading at 125 C with AVCC0 at 3.3 V.
	cal := int64(renesas.TSN.TSCDRH.Get())<<8 | int64(renesas.TSN.TSCDRL.Get())
	v1 := 3_300_000 * cal / 4096
	vs := 1_430_000 * ts / ref
	// The slope is -3.65 mV/C.
	return int32(125_000 - (vs-v1)*1000/3650)
}

func startADC() {
	adc := renesas.ADC140
	adc.ADCSR.Set(renesas.ADC140_ADCSR_ADST_Msk)
	for adc.ADCSR.HasBits(renesas.ADC140_ADCSR_ADST_Msk) {
	}
}

func sampleStateReg(ch uint8) *volatile.Register8 {
	if ch >= 16 {
		return &renesas.ADC140.ADSSTRL
	}
	return (*volatile.Register8)(unsafe.Add(unsafe.Pointer(&renesas.ADC140.ADSSTR0), int(ch)))
}

// channel returns the ANxxx channel of the pin.
// RA4M1 User's Manual r01uh0887ej0110, section 1.7, pin lists.
func (a ADC) channel() (uint8, bool) {
	switch a.Pin {
	case P0_00, P0_01, P0_02, P0_03, P0_04:
		return uint8(a.Pin - P0_00), true
	case P0_05, P0_06, P0_07, P0_08:
		return uint8(a.Pin-P0_05) + 11, true
	case P0_10, P0_11, P0_12, P0_13, P0_14, P0_15:
		return uint8(a.Pin-P0_10) + 5, true
	case P1_00, P1_01, P1_02, P1_03:
		return 22 - uint8(a.Pin-P1_00), true
	case P5_00, P5_01, P5_02:
		return uint8(a.Pin-P5_00) + 16, true
	case P5_03, P5_04, P5_05:
		return uint8(a.Pin-P5_03) + 23, true
	}
	return 0, false
}
