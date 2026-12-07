//go:build esp32c5

package machine

import (
	"device/esp"
	"errors"
	"runtime/volatile"
	"unsafe"
)

// ENCAL_GND routes internal ground to the ADC input during self-calibration.
// See ESP-IDF soc/esp32c5/include/soc/regi2c_saradc.h.
const (
	adc1EncalGndAddr = uint8(0x8)
	adc1EncalGndMSB  = uint8(1)
	adc1EncalGndLSB  = uint8(1)
	adc2EncalGndAddr = uint8(0x8)
	adc2EncalGndMSB  = uint8(3)
	adc2EncalGndLSB  = uint8(3)
)

// newRegI2C returns the regI2C for the ESP32-C5: hostID=0, drefInit=1.
// See ESP-IDF hal/esp32c5/include/hal/adc_ll.h adc_ll_calibration_init.
func newRegI2C() regI2C { return regI2C{hostID: 0, drefInit: 1} }

// atten11dB is the highest attenuation, 12 dB on the ESP32-C5.
const atten11dB = 3

// pwdetConf is PWDET_CONF_REG in ESP-IDF soc/esp32c5/register/soc/reg_base.h.
// Bits 24 and 23 force the SAR power on. See hal/esp32c5/include/hal/sar_ctrl_ll.h.
const (
	pwdetConf          = uintptr(0x600A0810)
	pwdetSarPowerForce = uint32(1 << 24)
	pwdetSarPowerCntl  = uint32(1 << 23)
)

// InitADC initialises the APB_SARADC. It follows s_sar_power_acquire in
// ESP-IDF esp_hw_support/port/esp32c5/sar_periph_ctrl.c.
func InitADC() {
	esp.PCR.SetSARADC_CONF_SARADC_CLK_EN(1)
	esp.PCR.SetSARADC_CONF_SARADC_REG_CLK_EN(1)
	esp.PCR.SetSARADC_CONF_SARADC_RST_EN(1)
	esp.PCR.SetSARADC_CONF_SARADC_RST_EN(0)
	esp.PCR.SetSARADC_CONF_SARADC_REG_RST_EN(1)
	esp.PCR.SetSARADC_CONF_SARADC_REG_RST_EN(0)

	// Modem front end clocks. See hal/esp32c5/modem_clock_hal.c modem_clock_hal_enable_modem_common_fe_clock.
	esp.MODEM_SYSCON.SetCLK_CONF1_CLK_FE_APB_EN(1)
	esp.MODEM_SYSCON.SetCLK_CONF1_CLK_FE_80M_EN(1)

	// regI2C for the SAR ADC. See hal/esp32c5/include/hal/regi2c_ctrl_ll.h.
	esp.PMU.SetRF_PWC_PERIF_I2C_RSTB(0)
	esp.PMU.SetRF_PWC_XPD_PERIF_I2C(1)
	esp.PMU.SetRF_PWC_PERIF_I2C_RSTB(1)

	pwdet := (*volatile.Register32)(unsafe.Pointer(pwdetConf))
	pwdet.SetBits(pwdetSarPowerForce | pwdetSarPowerCntl)

	// PLL_F80M is clock select 2, and its clock gate is off after boot.
	// See hal/esp32c5/include/hal/adc_ll.h adc_ll_digi_clk_sel.
	esp.PCR.SetPLL_DIV_CLK_EN_PLL_80M_CLK_EN(1)
	esp.PCR.SetSARADC_CLKM_CONF_SARADC_CLKM_SEL(2)
	esp.PCR.SetSARADC_CLKM_CONF_SARADC_CLKM_DIV_NUM(15)
	esp.PCR.SetSARADC_CLKM_CONF_SARADC_CLKM_DIV_B(1)
	esp.PCR.SetSARADC_CLKM_CONF_SARADC_CLKM_DIV_A(0)
	esp.PCR.SetSARADC_CLKM_CONF_SARADC_CLKM_EN(1)

	esp.APB_SARADC.SetCTRL_XPD_SAR_FORCE(3)
	esp.APB_SARADC.SetCTRL_SAR_CLK_GATED(1)
	esp.APB_SARADC.SetCTRL_SAR_CLK_DIV(1)

	adcSelfCalibrate()
}

// ESP32-C5 ADC1 channels 0 to 5 are GPIO1 to GPIO6. There is no ADC2.
// See ESP-IDF soc/esp32c5/include/soc/adc_channel.h.
func (a ADC) Configure(config ADCConfig) error {
	if a.Pin < 1 || a.Pin > 6 {
		return errors.New("invalid ADC pin for ESP32-C5")
	}
	a.Pin.Configure(PinConfig{Mode: PinAnalog})
	return nil
}

// Get performs a single ADC1 conversion and returns a 16-bit value.
// The raw 12-bit result (0..4095) is left-shifted by 4 to fill 16 bits.
func (a ADC) Get() uint16 {
	if a.Pin < 1 || a.Pin > 6 {
		return 0
	}
	esp.APB_SARADC.SetONETIME_SAMPLE_SARADC1_ONETIME_SAMPLE(0)
	esp.APB_SARADC.SetONETIME_SAMPLE_ONETIME_CHANNEL(uint32(a.Pin - 1))
	esp.APB_SARADC.SetONETIME_SAMPLE_ONETIME_ATTEN(atten11dB)
	esp.APB_SARADC.SetONETIME_SAMPLE_SARADC1_ONETIME_SAMPLE(1)
	raw := readADC1()
	esp.APB_SARADC.SetONETIME_SAMPLE_SARADC1_ONETIME_SAMPLE(0)
	return uint16(raw) << 4
}

// readADC1 performs a single ADC1 conversion and returns the raw 12-bit result.
func readADC1() uint32 {
	esp.APB_SARADC.SetINT_CLR_ADC1_DONE(1)
	esp.APB_SARADC.SetONETIME_SAMPLE_ONETIME_START(0)
	esp.APB_SARADC.SetONETIME_SAMPLE_ONETIME_START(1)
	for esp.APB_SARADC.GetINT_RAW_ADC1_DONE() == 0 {
	}
	raw := esp.APB_SARADC.GetSAR1DATA_STATUS_SARADC1_DATA() & 0xfff
	esp.APB_SARADC.SetONETIME_SAMPLE_ONETIME_START(0)
	return raw
}

// regI2C master on the ESP32-C5. See ESP-IDF esp_rom/patches/esp_rom_hp_regi2c_esp32c5.c.
const (
	regI2CBusy      = uint32(1 << 25)
	regI2CWrCntl    = uint32(1 << 24)
	regI2CSarMstSel = uint32(1 << 11)          // ANA_CONF2
	regI2CSarRdMask = ^uint32(1<<9) & 0xFFFFFF // ANA_CONF1
)

// sarEnable enables the regI2C master clock.
// See ESP-IDF hal/esp32c5/include/hal/regi2c_ctrl_ll.h.
func (r regI2C) sarEnable() {
	initModemClockGates()
	esp.MODEM_LPCON.SetCLK_CONF_CLK_I2C_MST_EN(1)
}

// initModemClockGates sets the modem clock gate maps so the regI2C master runs.
// See ESP-IDF esp_hw_support/modem_clock.c modem_clock_module_icg_map_init_all.
func initModemClockGates() {
	const active, modem = 1 << 2, 1 << 1
	sy, lp := esp.MODEM_SYSCON, esp.MODEM_LPCON
	sy.SetCLK_CONF_POWER_ST_CLK_MODEM_APB_ST_MAP(sy.GetCLK_CONF_POWER_ST_CLK_MODEM_APB_ST_MAP() | active | modem)
	sy.SetCLK_CONF_POWER_ST_CLK_MODEM_PERI_ST_MAP(sy.GetCLK_CONF_POWER_ST_CLK_MODEM_PERI_ST_MAP() | active)
	sy.SetCLK_CONF_POWER_ST_CLK_WIFI_ST_MAP(sy.GetCLK_CONF_POWER_ST_CLK_WIFI_ST_MAP() | active | modem)
	sy.SetCLK_CONF_POWER_ST_CLK_BT_ST_MAP(sy.GetCLK_CONF_POWER_ST_CLK_BT_ST_MAP() | active)
	sy.SetCLK_CONF_POWER_ST_CLK_FE_ST_MAP(sy.GetCLK_CONF_POWER_ST_CLK_FE_ST_MAP() | active | modem)
	sy.SetCLK_CONF_POWER_ST_CLK_ZB_ST_MAP(sy.GetCLK_CONF_POWER_ST_CLK_ZB_ST_MAP() | active)
	lp.SetCLK_CONF_POWER_ST_CLK_LP_APB_ST_MAP(lp.GetCLK_CONF_POWER_ST_CLK_LP_APB_ST_MAP() | active | modem)
	lp.SetCLK_CONF_POWER_ST_CLK_I2C_MST_ST_MAP(lp.GetCLK_CONF_POWER_ST_CLK_I2C_MST_ST_MAP() | active | modem)
	lp.SetCLK_CONF_POWER_ST_CLK_COEX_ST_MAP(lp.GetCLK_CONF_POWER_ST_CLK_COEX_ST_MAP() | active | modem)
	lp.SetCLK_CONF_POWER_ST_CLK_WIFIPWR_ST_MAP(lp.GetCLK_CONF_POWER_ST_CLK_WIFIPWR_ST_MAP() | active | modem)
}

// ctrl selects the SAR block and returns the I2C control register to use.
func (r regI2C) ctrl() *volatile.Register32 {
	esp.I2C_ANA_MST.ANA_CONF1.Set(regI2CSarRdMask)
	if esp.I2C_ANA_MST.ANA_CONF2.Get()&regI2CSarMstSel != 0 {
		return &esp.I2C_ANA_MST.I2C0_CTRL
	}
	return &esp.I2C_ANA_MST.I2C1_CTRL
}

// writeMask updates the [msb:lsb] bitfield of a SAR ADC regI2C register.
// It matches regi2c_write_mask_impl in ESP-IDF.
func (r regI2C) writeMask(regAddr, msb, lsb, data uint8) {
	ctrl := r.ctrl()
	for ctrl.Get()&regI2CBusy != 0 {
	}
	ctrl.Set(uint32(i2cSarADC) | uint32(regAddr)<<8)
	for ctrl.Get()&regI2CBusy != 0 {
	}
	cur := (ctrl.Get() >> 16) & 0xff

	mask := uint32(1<<(msb-lsb+1)-1) << lsb
	cur &^= mask
	cur |= uint32(data&(1<<(msb-lsb+1)-1)) << lsb

	ctrl.Set(uint32(i2cSarADC) | uint32(regAddr)<<8 | regI2CWrCntl | (cur&0xff)<<16)
	for ctrl.Get()&regI2CBusy != 0 {
	}
}

const (
	adcCalTimes    = 15
	adcCalRtcMagic = uint32(0xADC1C501)
	adcCalInitMin  = uint32(1000)
	adcCalInitMax  = uint32(4096)
)

// adcSelfCalibrate runs a self-calibration for ADC1. The result is kept in
// LP_AON scratch registers so it survives a reset.
func adcSelfCalibrate() {
	reg := newRegI2C()
	reg.sarEnable()

	code, ok := uint32(0), false
	if esp.LP_AON.GetSTORE0() == adcCalRtcMagic {
		code = esp.LP_AON.GetSTORE1()
		ok = code >= adcCalInitMin && code <= adcCalInitMax
	}
	calSetupADC1()
	reg.calibrationInit(0)
	reg.calibrationPrepare(0)
	if !ok {
		code = reg.calibrateBinarySearch(0, adcCalTimes, readADC1)
		code = min(max(code, adcCalInitMin), adcCalInitMax)
		esp.LP_AON.SetSTORE0(adcCalRtcMagic)
		esp.LP_AON.SetSTORE1(code)
	}
	reg.setCalibrationParam(0, code)
	reg.calibrationFinish(0)
}

func calSetupADC1() {
	esp.APB_SARADC.SetONETIME_SAMPLE_ONETIME_ATTEN(atten11dB)
	esp.APB_SARADC.SetONETIME_SAMPLE_ONETIME_CHANNEL(0)
	esp.APB_SARADC.SetONETIME_SAMPLE_SARADC1_ONETIME_SAMPLE(1)
}
