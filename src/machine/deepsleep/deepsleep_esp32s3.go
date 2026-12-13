//go:build esp32s3

package deepsleep

import (
	"device/esp"
	"machine"
)

const (
	// Wakeup source, ESP-IDF esp32s3 rtc.h.
	rtcExt1TrigEn = 1 << 1

	// Analog register block and host, ESP-IDF esp32s3 regi2c_dig_reg.h.
	i2cDigReg = 0x6D
	i2cHostID = 1

	// Deep sleep values from ESP-IDF esp32s3 rtc.h and rtc_sleep.c rtc_sleep_get_default_config.
	rtcDbias1V10                  = 23
	dbgAttenDeepSleep             = 14
	ulpTouchStartWaitInSlp        = 0xFF
	rtcPinCount                   = 22
	usbDMPin, usbDPPin            = 19, 20
	allRTCPins             uint32 = 1<<rtcPinCount - 1
)

var (
	wakeMask  uint32
	wakeLevel bool
)

func init() {
	// Return the pads that WakeOnPin held through the last sleep to GPIO.
	held := esp.RTC_CNTL.PAD_HOLD.Get() & allRTCPins
	for pin := 0; held != 0; pin++ {
		if held&(1<<pin) != 0 {
			esp.RTC_IO.RTC_PAD[pin].ClearBits(esp.RTC_IO_RTC_PAD_MUX_SEL)
			held &^= 1 << pin
		}
	}
	esp.RTC_CNTL.PAD_HOLD.ClearBits(allRTCPins)
}

// WakeOnPin wakes the chip when pin is at level. GPIO0 to GPIO21 can wake
// the chip, apart from the USB pins GPIO19 and GPIO20. All pins share one level.
func WakeOnPin(pin machine.Pin, level bool) error {
	if pin >= rtcPinCount || pin == usbDMPin || pin == usbDPPin {
		return ErrPin
	}
	if wakeMask != 0 && level != wakeLevel {
		return ErrPin
	}

	// Route the pad to RTC, ESP-IDF esp32s3 rtc_io_ll.h and esp_sleep.c ext1_wakeup_prepare.
	pull := uint32(esp.RTC_IO_RTC_PAD_RUE)
	if level {
		pull = esp.RTC_IO_RTC_PAD_RDE
	}
	esp.SENS.SetSAR_PERI_CLK_GATE_CONF_IOMUX_CLK_EN(1)
	pad := &esp.RTC_IO.RTC_PAD[pin]
	v := pad.Get() &^ (esp.RTC_IO_RTC_PAD_FUN_SEL_Msk | esp.RTC_IO_RTC_PAD_RUE | esp.RTC_IO_RTC_PAD_RDE)
	pad.Set(v | esp.RTC_IO_RTC_PAD_MUX_SEL | esp.RTC_IO_RTC_PAD_FUN_IE | pull)

	wakeMask |= 1 << pin
	wakeLevel = level
	return nil
}

// preparePins holds the wake pins through the sleep and returns their wake
// source, ESP-IDF esp32s3 rtc_cntl_ll.h rtc_cntl_ll_ext1_set_wakeup_pins.
func preparePins() uint32 {
	if wakeMask == 0 {
		return 0
	}
	r := esp.RTC_CNTL
	r.PAD_HOLD.SetBits(wakeMask)
	r.EXT_WAKEUP1.SetBits(esp.RTC_CNTL_EXT_WAKEUP1_STATUS_CLR)
	r.EXT_WAKEUP1.Set(r.EXT_WAKEUP1.Get()&^esp.RTC_CNTL_EXT_WAKEUP1_SEL_Msk | wakeMask<<esp.RTC_CNTL_EXT_WAKEUP1_SEL_Pos)
	if wakeLevel {
		r.EXT_WAKEUP_CONF.SetBits(esp.RTC_CNTL_EXT_WAKEUP_CONF_EXT_WAKEUP1_LV)
	} else {
		r.EXT_WAKEUP_CONF.ClearBits(esp.RTC_CNTL_EXT_WAKEUP_CONF_EXT_WAKEUP1_LV)
	}
	return rtcExt1TrigEn
}

// powerDown sets the deep sleep power domains and voltages, ESP-IDF esp32s3
// rtc_sleep.c rtc_sleep_init.
func powerDown() {
	r := esp.RTC_CNTL

	// ESP-IDF esp32s3 rtc_init.c clears these force bits at boot, TinyGo does not.
	r.DIG_ISO.ClearBits(esp.RTC_CNTL_DIG_ISO_DG_WRAP_FORCE_NOISO | esp.RTC_CNTL_DIG_ISO_DG_WRAP_FORCE_ISO |
		esp.RTC_CNTL_DIG_ISO_WIFI_FORCE_NOISO | esp.RTC_CNTL_DIG_ISO_WIFI_FORCE_ISO |
		esp.RTC_CNTL_DIG_ISO_BT_FORCE_NOISO | esp.RTC_CNTL_DIG_ISO_BT_FORCE_ISO |
		esp.RTC_CNTL_DIG_ISO_CPU_TOP_FORCE_NOISO | esp.RTC_CNTL_DIG_ISO_CPU_TOP_FORCE_ISO |
		esp.RTC_CNTL_DIG_ISO_DG_PERI_FORCE_NOISO | esp.RTC_CNTL_DIG_ISO_DG_PERI_FORCE_ISO)
	r.DIG_PWC.ClearBits(esp.RTC_CNTL_DIG_PWC_DG_WRAP_FORCE_PU | esp.RTC_CNTL_DIG_PWC_WIFI_FORCE_PU |
		esp.RTC_CNTL_DIG_PWC_BT_FORCE_PU | esp.RTC_CNTL_DIG_PWC_CPU_TOP_FORCE_PU | esp.RTC_CNTL_DIG_PWC_DG_PERI_FORCE_PU |
		esp.RTC_CNTL_DIG_PWC_CPU_TOP_PD_EN | esp.RTC_CNTL_DIG_PWC_DG_PERI_PD_EN)
	r.PWC.ClearBits(esp.RTC_CNTL_PWC_FORCE_NOISO | esp.RTC_CNTL_PWC_FORCE_ISO | esp.RTC_CNTL_PWC_FORCE_PU)

	// Wi-Fi, digital and RTC peripheral domains off, RTC memory kept.
	r.DIG_PWC.SetBits(esp.RTC_CNTL_DIG_PWC_WIFI_PD_EN | esp.RTC_CNTL_DIG_PWC_DG_WRAP_PD_EN | esp.RTC_CNTL_DIG_PWC_LSLP_MEM_FORCE_PU)
	r.PWC.SetBits(esp.RTC_CNTL_PWC_PD_EN | esp.RTC_CNTL_PWC_FASTMEM_FORCE_LPU | esp.RTC_CNTL_PWC_SLOWMEM_FORCE_LPU)

	rom_i2c_writeReg_Mask(i2cDigReg, i2cHostID, 5, 4, 0, rtcDbias1V10) // EXT_RTC_DREG_SLEEP
	rom_i2c_writeReg_Mask(i2cDigReg, i2cHostID, 7, 4, 0, 0)            // EXT_DIG_DREG_SLEEP
	bias := r.BIAS_CONF.Get() &^ (esp.RTC_CNTL_BIAS_CONF_DBG_ATTEN_DEEP_SLP_Msk | esp.RTC_CNTL_BIAS_CONF_DBG_ATTEN_MONITOR_Msk)
	r.BIAS_CONF.Set(bias | dbgAttenDeepSleep<<esp.RTC_CNTL_BIAS_CONF_DBG_ATTEN_DEEP_SLP_Pos |
		esp.RTC_CNTL_BIAS_CONF_BIAS_SLEEP_DEEP_SLP | esp.RTC_CNTL_BIAS_CONF_PD_CUR_DEEP_SLP |
		esp.RTC_CNTL_BIAS_CONF_BIAS_SLEEP_MONITOR | esp.RTC_CNTL_BIAS_CONF_PD_CUR_MONITOR)

	r.ANA_CONF.ClearBits(esp.RTC_CNTL_ANA_CONF_CKGEN_I2C_PU | esp.RTC_CNTL_ANA_CONF_PLL_I2C_PU |
		esp.RTC_CNTL_ANA_CONF_RFRX_PBUS_PU | esp.RTC_CNTL_ANA_CONF_TXRF_I2C_PU)
	r.OPTIONS0.ClearBits(esp.RTC_CNTL_OPTIONS0_BB_I2C_FORCE_PU | esp.RTC_CNTL_OPTIONS0_XTL_FORCE_PU)
	r.RTC.SetBits(esp.RTC_CNTL_RTC_REGULATOR_FORCE_PU)
	r.CLK_CONF.ClearBits(esp.RTC_CNTL_CLK_CONF_CK8M_FORCE_PU | esp.RTC_CNTL_CLK_CONF_XTAL_GLOBAL_FORCE_NOGATING)
	r.SDIO_CONF.ClearBits(esp.RTC_CNTL_SDIO_CONF_SDIO_FORCE)
	r.SDIO_CONF.SetBits(esp.RTC_CNTL_SDIO_CONF_SDIO_REG_PD_EN)
	r.SetTIMER2_ULPCP_TOUCH_START_WAIT(ulpTouchStartWaitInSlp)
}
