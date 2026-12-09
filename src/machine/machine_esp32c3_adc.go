//go:build esp32c3

package machine

import (
	"device/esp"
	"errors"
	"runtime/volatile"
)

// ENCAL_GND routes internal ground to the ADC input during self-calibration.
// See ESP-IDF soc/esp32c3/include/soc/regi2c_saradc.h.
const (
	adc1EncalGndAddr = 0x7
	adc1EncalGndMSB  = 5
	adc1EncalGndLSB  = 5
	adc2EncalGndAddr = 0x7
	adc2EncalGndMSB  = 7
	adc2EncalGndLSB  = 7
)

// newRegI2C returns the regI2C configured for ESP32-C3: hostID=0, drefInit=1.
func newRegI2C() regI2C { return regI2C{hostID: 0, drefInit: 1} }

const (
	// ADC attenuation values for ESP32-C3 APB_SARADC.
	// 0 dB  : ~0 .. 1.1 V
	// 11 dB : ~0 .. 3.3 V (matches typical VDD)
	atten0dB  = 0
	atten11dB = 3
)

func InitADC() {
	esp.SYSTEM.SetPERIP_RST_EN0_APB_SARADC_RST(1)
	esp.SYSTEM.SetPERIP_CLK_EN0_APB_SARADC_CLK_EN(1)
	esp.SYSTEM.SetPERIP_RST_EN0_APB_SARADC_RST(0)

	esp.RTC_CNTL.SetANA_CONF_SAR_I2C_PU(1)
	esp.RTC_CNTL.SetSENSOR_CTRL_FORCE_XPD_SAR(1)
	esp.APB_SARADC.SetCTRL_XPD_SAR_FORCE(1)
	esp.APB_SARADC.SetFSM_WAIT_XPD_WAIT(8)
	esp.APB_SARADC.SetFSM_WAIT_RSTB_WAIT(8)
	esp.APB_SARADC.SetFSM_WAIT_STANDBY_WAIT(100)
	esp.APB_SARADC.SetCLKM_CONF_CLK_SEL(2)
	esp.APB_SARADC.SetCLKM_CONF_CLKM_DIV_NUM(1)
	esp.APB_SARADC.SetCLKM_CONF_CLKM_DIV_B(0)
	esp.APB_SARADC.SetCLKM_CONF_CLKM_DIV_A(0)
	esp.APB_SARADC.SetCLKM_CONF_CLK_EN(1)

	adcSelfCalibrate()
}

// ESP32-C3: ADC1 = GPIO0–GPIO4 (ch 0–4), ADC2 = GPIO5 (ch 0). ADC2 shares with Wi‑Fi;
// readings may be noisy when Wi‑Fi is active.
func (a ADC) Configure(config ADCConfig) error {
	if a.Pin > 5 {
		return errors.New("invalid ADC pin for ESP32-C3")
	}
	a.Pin.Configure(PinConfig{Mode: PinAnalog})
	return nil
}

func (a ADC) Get() uint16 {
	if a.Pin > 5 {
		return 0
	}
	adc1 := a.Pin <= 4
	esp.APB_SARADC.SetONETIME_SAMPLE_ONETIME_ATTEN(atten11dB)
	esp.APB_SARADC.SetINT_CLR_ADC1_DONE(1)
	esp.APB_SARADC.SetINT_CLR_ADC2_DONE(1)
	esp.APB_SARADC.SetONETIME_SAMPLE_ONETIME_START(0)
	var raw uint32
	if adc1 {
		esp.APB_SARADC.SetONETIME_SAMPLE_ONETIME_CHANNEL(uint32(a.Pin))
		esp.APB_SARADC.SetONETIME_SAMPLE_SARADC1_ONETIME_SAMPLE(1)
		esp.APB_SARADC.SetONETIME_SAMPLE_ONETIME_START(1)
		for esp.APB_SARADC.GetINT_RAW_ADC1_DONE() == 0 {
		}
		raw = esp.APB_SARADC.GetSAR1DATA_STATUS_SARADC1_DATA()
		esp.APB_SARADC.SetONETIME_SAMPLE_ONETIME_START(0)
		esp.APB_SARADC.SetONETIME_SAMPLE_SARADC1_ONETIME_SAMPLE(0)
	} else {
		// ADC2: GPIO5 = channel 0. Grant arbiter to ADC2 first, then set channel and start.
		esp.APB_SARADC.SetONETIME_SAMPLE_SARADC1_ONETIME_SAMPLE(0)
		esp.APB_SARADC.SetARB_CTRL_APB_FORCE(1)
		esp.APB_SARADC.SetARB_CTRL_GRANT_FORCE(1)
		esp.APB_SARADC.SetONETIME_SAMPLE_ONETIME_CHANNEL(8) // (1<<3)|0 for ADC2 channel 0
		esp.APB_SARADC.SetONETIME_SAMPLE_SARADC2_ONETIME_SAMPLE(1)
		esp.APB_SARADC.SetONETIME_SAMPLE_ONETIME_START(1)
		for esp.APB_SARADC.GetINT_RAW_ADC2_DONE() == 0 {
		}
		raw = esp.APB_SARADC.GetSAR2DATA_STATUS_SARADC2_DATA()
		esp.APB_SARADC.SetONETIME_SAMPLE_ONETIME_START(0)
		esp.APB_SARADC.SetONETIME_SAMPLE_SARADC2_ONETIME_SAMPLE(0)
		esp.APB_SARADC.SetARB_CTRL_APB_FORCE(0)
		esp.APB_SARADC.SetARB_CTRL_GRANT_FORCE(0)
	}
	return uint16(raw&0xfff) << 4
}

// The ESP32-C3 has no separate ADC2 calibration. ESP-IDF uses the ADC1 init code for both units.
const hasADC2 = true

func adcCalStore() (store0, store1 *volatile.Register32) {
	return &esp.RTC_CNTL.STORE0, &esp.RTC_CNTL.STORE1
}

// calSetupADC2 configures APB_SARADC for oneshot sampling on ADC2 (GPIO5, ch 0).
// On C3, onetime_channel = (unit<<3)|channel → ADC2 ch0 = 8.
func calSetupADC2() {
	esp.APB_SARADC.SetONETIME_SAMPLE_ONETIME_ATTEN(atten11dB)
	esp.APB_SARADC.SetONETIME_SAMPLE_ONETIME_CHANNEL(8) // (1<<3)|0 for ADC2
	esp.APB_SARADC.SetARB_CTRL_APB_FORCE(1)
	esp.APB_SARADC.SetARB_CTRL_GRANT_FORCE(1)
	esp.APB_SARADC.SetONETIME_SAMPLE_SARADC2_ONETIME_SAMPLE(1)
}

// readADC2 performs a single ADC2 conversion and returns the raw 12‑bit result (0..4095).
func readADC2() uint32 {
	esp.APB_SARADC.SetINT_CLR_ADC2_DONE(1)
	esp.APB_SARADC.SetONETIME_SAMPLE_ONETIME_START(0)
	esp.APB_SARADC.SetONETIME_SAMPLE_ONETIME_START(1)
	for esp.APB_SARADC.GetINT_RAW_ADC2_DONE() == 0 {
	}
	raw := esp.APB_SARADC.GetSAR2DATA_STATUS_SARADC2_DATA() & 0xfff
	esp.APB_SARADC.SetONETIME_SAMPLE_ONETIME_START(0)
	esp.APB_SARADC.SetARB_CTRL_APB_FORCE(0)
	esp.APB_SARADC.SetARB_CTRL_GRANT_FORCE(0)
	return uint32(raw)
}
