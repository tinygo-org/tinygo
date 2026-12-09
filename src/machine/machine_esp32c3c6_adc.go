//go:build esp32c3 || esp32c5 || esp32c6

package machine

import "device/esp"

const (
	adcCalInitMin = 1000
	adcCalInitMax = 4096
)

// adcSelfCalibrate sets the ADC1 init code from the scratch registers or from a
// self-calibration. eFuse is not used because the ADC calibration fields are often unprogrammed.
func adcSelfCalibrate() {
	reg := newRegI2C()
	reg.sarEnable()

	code, ok := restoreCalibration()
	calSetupADC1()
	reg.calibrationInit(0)
	reg.calibrationPrepare(0)
	if !ok {
		code = min(max(reg.calibrateBinarySearch(0, readADC1), adcCalInitMin), adcCalInitMax)
		saveCalibration(code)
	}
	reg.setCalibrationParam(0, code)
	reg.calibrationFinish(0)

	if hasADC2 {
		reg.calibrationInit(1)
		reg.calibrationPrepare(1)
		reg.setCalibrationParam(1, code)
		reg.calibrationFinish(1)
	}
}

// calSetupADC1 configures APB_SARADC for oneshot sampling on ADC1 channel 0
// with fixed attenuation. This is used only during self-calibration.
func calSetupADC1() {
	esp.APB_SARADC.SetONETIME_SAMPLE_ONETIME_ATTEN(atten11dB)
	esp.APB_SARADC.SetONETIME_SAMPLE_ONETIME_CHANNEL(0)
	esp.APB_SARADC.SetONETIME_SAMPLE_SARADC1_ONETIME_SAMPLE(1)
}

// readADC1 performs a single ADC1 conversion using the APB_SARADC
// oneshot path and returns the raw 12-bit result (0..4095).
func readADC1() uint32 {
	esp.APB_SARADC.SetINT_CLR_ADC1_DONE(1)
	esp.APB_SARADC.SetONETIME_SAMPLE_ONETIME_START(0)
	esp.APB_SARADC.SetONETIME_SAMPLE_ONETIME_START(1)
	for esp.APB_SARADC.GetINT_RAW_ADC1_DONE() == 0 {
	}
	raw := esp.APB_SARADC.GetSAR1DATA_STATUS_SARADC1_DATA() & 0xfff
	esp.APB_SARADC.SetONETIME_SAMPLE_ONETIME_START(0)
	return uint32(raw)
}
