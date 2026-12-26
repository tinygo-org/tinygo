//go:build esp32c3

package deepsleep

import (
	"device/esp"
	"machine"
)

const (
	// Wakeup source, ESP-IDF components/soc/esp32c3/include/soc/rtc.h.
	rtcGPIOTrigEn = 1 << 2

	// ESP-IDF components/hal/include/hal/gpio_types.h.
	gpioIntrLowLevel  = 4
	gpioIntrHighLevel = 5

	// Analog register blocks and host, ESP-IDF esp32c3 regi2c_dig_reg.h and regi2c_ulp.h.
	i2cDigReg = 0x6D
	i2cULP    = 0x61
	i2cHostID = 0

	// RTC regulator about 0.7 V in deep sleep, ESP-IDF esp32c3 rtc_sleep.c.
	rtcDbiasDeepSleep = 25
)

var wakeMask uint32

func init() {
	// Release the pad hold that WakeOnPin left on through the last sleep.
	esp.RTC_CNTL.PAD_HOLD.ClearBits(0x3f)
}

// WakeOnPin wakes the chip when pin is at level. Only GPIO0 to GPIO5 can
// wake the chip. Call it again for more pins.
func WakeOnPin(pin machine.Pin, level bool) error {
	if pin > 5 {
		return ErrPin
	}

	// ESP-IDF esp32c3 gpio_ll.h gpio_ll_deepsleep_wakeup_enable.
	intr := uint32(gpioIntrLowLevel)
	mode := machine.PinInputPullup
	if level {
		intr = gpioIntrHighLevel
		mode = machine.PinInputPulldown
	}
	pin.Configure(machine.PinConfig{Mode: mode})

	r := esp.RTC_CNTL
	r.GPIO_WAKEUP.SetBits(esp.RTC_CNTL_GPIO_WAKEUP_GPIO_PIN_CLK_GATE)
	r.EXT_WAKEUP_CONF.SetBits(esp.RTC_CNTL_EXT_WAKEUP_CONF_GPIO_WAKEUP_FILTER)
	shift := esp.RTC_CNTL_GPIO_WAKEUP_GPIO_PIN0_INT_TYPE_Pos - uint32(pin)*3
	v := r.GPIO_WAKEUP.Get() &^ (7 << shift)
	v |= intr<<shift | 1<<(esp.RTC_CNTL_GPIO_WAKEUP_GPIO_PIN0_WAKEUP_ENABLE_Pos-uint32(pin))
	r.GPIO_WAKEUP.Set(v)

	wakeMask |= 1 << pin
	return nil
}

// preparePins holds the wake pins through the sleep and returns their wake
// source, ESP-IDF esp_sleep.c gpio_deep_sleep_wakeup_prepare.
func preparePins() uint32 {
	if wakeMask == 0 {
		return 0
	}
	r := esp.RTC_CNTL
	r.PAD_HOLD.SetBits(wakeMask)
	r.SetGPIO_WAKEUP_GPIO_WAKEUP_STATUS_CLR(1)
	r.SetGPIO_WAKEUP_GPIO_WAKEUP_STATUS_CLR(0)
	return rtcGPIOTrigEn
}

// powerDown sets the deep sleep power domains and voltages, ESP-IDF esp32c3
// rtc_sleep.c rtc_sleep_init.
func powerDown() {
	r := esp.RTC_CNTL

	// ESP-IDF rtc_init clears these force bits at boot, TinyGo does not.
	r.DIG_PWC.ClearBits(esp.RTC_CNTL_DIG_PWC_DG_WRAP_FORCE_PU | esp.RTC_CNTL_DIG_PWC_WIFI_FORCE_PU |
		esp.RTC_CNTL_DIG_PWC_BT_FORCE_PU | esp.RTC_CNTL_DIG_PWC_CPU_TOP_FORCE_PU | esp.RTC_CNTL_DIG_PWC_DG_PERI_FORCE_PU)
	r.DIG_ISO.ClearBits(esp.RTC_CNTL_DIG_ISO_DG_WRAP_FORCE_NOISO | esp.RTC_CNTL_DIG_ISO_WIFI_FORCE_NOISO |
		esp.RTC_CNTL_DIG_ISO_BT_FORCE_NOISO | esp.RTC_CNTL_DIG_ISO_CPU_TOP_FORCE_NOISO | esp.RTC_CNTL_DIG_ISO_DG_PERI_FORCE_NOISO)
	r.DIG_PWC.SetBits(esp.RTC_CNTL_DIG_PWC_WIFI_PD_EN | esp.RTC_CNTL_DIG_PWC_BT_PD_EN |
		esp.RTC_CNTL_DIG_PWC_CPU_TOP_PD_EN | esp.RTC_CNTL_DIG_PWC_DG_PERI_PD_EN | esp.RTC_CNTL_DIG_PWC_DG_WRAP_PD_EN |
		esp.RTC_CNTL_DIG_PWC_LSLP_MEM_FORCE_PU | esp.RTC_CNTL_DIG_PWC_FASTMEM_FORCE_LPU)

	bias := r.BIAS_CONF.Get() &^ (esp.RTC_CNTL_BIAS_CONF_DBG_ATTEN_MONITOR_Msk | esp.RTC_CNTL_BIAS_CONF_BIAS_SLEEP_MONITOR_Msk |
		esp.RTC_CNTL_BIAS_CONF_PD_CUR_MONITOR_Msk | esp.RTC_CNTL_BIAS_CONF_DBG_ATTEN_DEEP_SLP_Msk)
	r.BIAS_CONF.Set(bias | esp.RTC_CNTL_BIAS_CONF_BIAS_SLEEP_DEEP_SLP_Msk | esp.RTC_CNTL_BIAS_CONF_PD_CUR_DEEP_SLP_Msk)
	rom_i2c_writeReg_Mask(i2cDigReg, i2cHostID, 5, 4, 0, rtcDbiasDeepSleep) // EXT_RTC_DREG_SLEEP
	rom_i2c_writeReg_Mask(i2cDigReg, i2cHostID, 7, 4, 0, 0)                 // EXT_DIG_DREG_SLEEP
	rom_i2c_writeReg_Mask(i2cULP, i2cHostID, 0, 2, 2, 0)                    // IR_FORCE_XPD_CK
	r.ANA_CONF.ClearBits(esp.RTC_CNTL_ANA_CONF_CKGEN_I2C_PU | esp.RTC_CNTL_ANA_CONF_PLL_I2C_PU |
		esp.RTC_CNTL_ANA_CONF_RFRX_PBUS_PU | esp.RTC_CNTL_ANA_CONF_TXRF_I2C_PU)
	r.OPTIONS0.ClearBits(esp.RTC_CNTL_OPTIONS0_BB_I2C_FORCE_PU | esp.RTC_CNTL_OPTIONS0_XTL_FORCE_PU)
	r.RTC_CNTL.SetBits(esp.RTC_CNTL_RTC_CNTL_REGULATOR_FORCE_PU)
	r.CLK_CONF.ClearBits(esp.RTC_CNTL_CLK_CONF_CK8M_FORCE_PU | esp.RTC_CNTL_CLK_CONF_CK8M_FORCE_NOGATING |
		esp.RTC_CNTL_CLK_CONF_XTAL_GLOBAL_FORCE_NOGATING)
	r.SDIO_CONF.ClearBits(esp.RTC_CNTL_SDIO_CONF_SDIO_FORCE)
	r.SDIO_CONF.SetBits(esp.RTC_CNTL_SDIO_CONF_SDIO_REG_PD_EN)
}
