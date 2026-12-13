//go:build esp32c3

package deepsleep

import (
	"device/esp"
	"machine"
	"runtime/interrupt"
	"runtime/volatile"
	"time"
)

// RetainedCount is the number of retained registers, RTC_CNTL STORE2 and
// STORE3. The ADC uses STORE0 and STORE1, the ROM uses STORE4 to STORE7.
const RetainedCount = 2

//export rom_i2c_writeReg_Mask
func rom_i2c_writeReg_Mask(block, hostID, reg, msb, lsb, data uint8)

const (
	// Wakeup sources, ESP-IDF components/soc/esp32c3/include/soc/rtc.h.
	rtcGPIOTrigEn  = 1 << 2
	rtcTimerTrigEn = 1 << 3

	// ESP-IDF components/hal/include/hal/gpio_types.h.
	gpioIntrLowLevel  = 4
	gpioIntrHighLevel = 5

	// Analog register blocks, ESP-IDF esp32c3 regi2c_dig_reg.h and regi2c_ulp.h.
	i2cDigReg = 0x6D
	i2cULP    = 0x61

	// RTC regulator about 0.7 V in deep sleep, ESP-IDF esp32c3 rtc_sleep.c.
	rtcDbiasDeepSleep = 25

	xtalHz           = 40_000_000
	slowCalCycles    = 1024
	slowClockDefault = 136_000
)

var (
	sleepTime time.Duration
	wakeMask  uint32

	retained = [RetainedCount]*volatile.Register32{&esp.RTC_CNTL.STORE2, &esp.RTC_CNTL.STORE3}
)

func init() {
	// Release the pad hold that WakeOnPin left on through the last sleep.
	esp.RTC_CNTL.PAD_HOLD.ClearBits(0x3f)
}

// WakeAfter sets the timer to wake the chip d after Sleep is called. Zero
// turns the timer off.
func WakeAfter(d time.Duration) error {
	if d < 0 {
		return ErrDuration
	}
	sleepTime = d
	return nil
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

// Sleep powers the chip down until a wake source fires. The wake is a reset.
// Sleep does not return, if the chip rejects the sleep it resets.
func Sleep() error {
	r := esp.RTC_CNTL

	wake := uint32(0)
	if sleepTime > 0 {
		ticks := durationTicks(sleepTime, slowClockHz())
		target := rtcTicks() + ticks
		r.INT_CLR.Set(esp.RTC_CNTL_INT_CLR_MAIN_TIMER)
		r.SLP_TIMER0.Set(uint32(target))
		r.SLP_TIMER1.Set(uint32(target>>32)&0xFFFF | esp.RTC_CNTL_SLP_TIMER1_MAIN_TIMER_ALARM_EN)
		wake |= rtcTimerTrigEn
	}
	if wakeMask != 0 {
		// Keep the pulls through the sleep, ESP-IDF esp_sleep.c gpio_deep_sleep_wakeup_prepare.
		r.PAD_HOLD.SetBits(wakeMask)
		r.SetGPIO_WAKEUP_GPIO_WAKEUP_STATUS_CLR(1)
		r.SetGPIO_WAKEUP_GPIO_WAKEUP_STATUS_CLR(0)
		wake |= rtcGPIOTrigEn
	}

	// Let the digital domains power down. ESP-IDF rtc_init clears these at boot.
	r.DIG_PWC.ClearBits(esp.RTC_CNTL_DIG_PWC_DG_WRAP_FORCE_PU | esp.RTC_CNTL_DIG_PWC_WIFI_FORCE_PU |
		esp.RTC_CNTL_DIG_PWC_BT_FORCE_PU | esp.RTC_CNTL_DIG_PWC_CPU_TOP_FORCE_PU | esp.RTC_CNTL_DIG_PWC_DG_PERI_FORCE_PU)
	r.DIG_ISO.ClearBits(esp.RTC_CNTL_DIG_ISO_DG_WRAP_FORCE_NOISO | esp.RTC_CNTL_DIG_ISO_WIFI_FORCE_NOISO |
		esp.RTC_CNTL_DIG_ISO_BT_FORCE_NOISO | esp.RTC_CNTL_DIG_ISO_CPU_TOP_FORCE_NOISO | esp.RTC_CNTL_DIG_ISO_DG_PERI_FORCE_NOISO)
	r.DIG_PWC.SetBits(esp.RTC_CNTL_DIG_PWC_WIFI_PD_EN | esp.RTC_CNTL_DIG_PWC_BT_PD_EN |
		esp.RTC_CNTL_DIG_PWC_CPU_TOP_PD_EN | esp.RTC_CNTL_DIG_PWC_DG_PERI_PD_EN | esp.RTC_CNTL_DIG_PWC_DG_WRAP_PD_EN |
		esp.RTC_CNTL_DIG_PWC_LSLP_MEM_FORCE_PU | esp.RTC_CNTL_DIG_PWC_FASTMEM_FORCE_LPU)

	// Sleep voltages and bias, ESP-IDF esp32c3 rtc_sleep.c rtc_sleep_init.
	bias := r.BIAS_CONF.Get() &^ (esp.RTC_CNTL_BIAS_CONF_DBG_ATTEN_MONITOR_Msk | esp.RTC_CNTL_BIAS_CONF_BIAS_SLEEP_MONITOR_Msk |
		esp.RTC_CNTL_BIAS_CONF_PD_CUR_MONITOR_Msk | esp.RTC_CNTL_BIAS_CONF_DBG_ATTEN_DEEP_SLP_Msk)
	r.BIAS_CONF.Set(bias | esp.RTC_CNTL_BIAS_CONF_BIAS_SLEEP_DEEP_SLP_Msk | esp.RTC_CNTL_BIAS_CONF_PD_CUR_DEEP_SLP_Msk)
	rom_i2c_writeReg_Mask(i2cDigReg, 0, 5, 4, 0, rtcDbiasDeepSleep) // EXT_RTC_DREG_SLEEP
	rom_i2c_writeReg_Mask(i2cDigReg, 0, 7, 4, 0, 0)                 // EXT_DIG_DREG_SLEEP
	rom_i2c_writeReg_Mask(i2cULP, 0, 0, 2, 2, 0)                    // IR_FORCE_XPD_CK
	r.ANA_CONF.ClearBits(esp.RTC_CNTL_ANA_CONF_CKGEN_I2C_PU | esp.RTC_CNTL_ANA_CONF_PLL_I2C_PU |
		esp.RTC_CNTL_ANA_CONF_RFRX_PBUS_PU | esp.RTC_CNTL_ANA_CONF_TXRF_I2C_PU)
	r.OPTIONS0.ClearBits(esp.RTC_CNTL_OPTIONS0_BB_I2C_FORCE_PU | esp.RTC_CNTL_OPTIONS0_XTL_FORCE_PU)
	r.RTC_CNTL.SetBits(esp.RTC_CNTL_RTC_CNTL_REGULATOR_FORCE_PU)
	r.CLK_CONF.ClearBits(esp.RTC_CNTL_CLK_CONF_CK8M_FORCE_PU | esp.RTC_CNTL_CLK_CONF_CK8M_FORCE_NOGATING |
		esp.RTC_CNTL_CLK_CONF_XTAL_GLOBAL_FORCE_NOGATING)
	r.SDIO_CONF.ClearBits(esp.RTC_CNTL_SDIO_CONF_SDIO_FORCE)
	r.SDIO_CONF.SetBits(esp.RTC_CNTL_SDIO_CONF_SDIO_REG_PD_EN)

	// Wake waits in slow clock cycles, ESP-IDF esp32c3 rtc_sleep.c rtc_sleep_low_init.
	timer1 := r.TIMER1.Get() &^ (0xFF<<esp.RTC_CNTL_TIMER1_PLL_BUF_WAIT_Pos | 0x3FF<<esp.RTC_CNTL_TIMER1_XTL_BUF_WAIT_Pos |
		0xFF<<esp.RTC_CNTL_TIMER1_CK8M_WAIT_Pos)
	r.TIMER1.Set(timer1 | 20<<esp.RTC_CNTL_TIMER1_PLL_BUF_WAIT_Pos | 100<<esp.RTC_CNTL_TIMER1_XTL_BUF_WAIT_Pos |
		20<<esp.RTC_CNTL_TIMER1_CK8M_WAIT_Pos)

	// Drop the USB pull-ups so the host enumerates the board again after the wake.
	esp.USB_DEVICE.CONF0.Set(esp.USB_DEVICE.CONF0.Get()&^(esp.USB_DEVICE_CONF0_DP_PULLUP|esp.USB_DEVICE_CONF0_DM_PULLUP) |
		esp.USB_DEVICE_CONF0_PAD_PULL_OVERRIDE)
	r.DIG_ISO.ClearBits(esp.RTC_CNTL_DIG_ISO_DG_PAD_FORCE_NOISO | esp.RTC_CNTL_DIG_ISO_DG_PAD_FORCE_UNHOLD)

	interrupt.Disable()
	// Run the CPU from the crystal so the PLL can power down.
	esp.SYSTEM.SYSCLK_CONF.Set(0)

	// ESP-IDF esp32c3 rtc_sleep.c rtc_sleep_start.
	r.WAKEUP_STATE.Set(r.WAKEUP_STATE.Get()&^esp.RTC_CNTL_WAKEUP_STATE_WAKEUP_ENA_Msk | wake<<esp.RTC_CNTL_WAKEUP_STATE_WAKEUP_ENA_Pos)
	r.SLP_REJECT_CONF.ClearBits(esp.RTC_CNTL_SLP_REJECT_CONF_SLEEP_REJECT_ENA_Msk)
	r.INT_CLR.Set(esp.RTC_CNTL_INT_CLR_SLP_REJECT | esp.RTC_CNTL_INT_CLR_SLP_WAKEUP)
	r.STATE0.SetBits(esp.RTC_CNTL_STATE0_SLP_REJECT_CAUSE_CLR)
	r.STATE0.SetBits(esp.RTC_CNTL_STATE0_SLEEP_EN)
	for !r.INT_RAW.HasBits(esp.RTC_CNTL_INT_RAW_SLP_REJECT | esp.RTC_CNTL_INT_RAW_SLP_WAKEUP) {
	}

	machine.CPUReset()
	return nil
}

// ReadRetained returns retained register i.
func ReadRetained(i int) uint32 {
	return retained[i].Get()
}

// WriteRetained sets retained register i. The value survives deep sleep and
// reset, not power on.
func WriteRetained(i int, value uint32) {
	retained[i].Set(value)
}

// rtcTicks reads the 48 bit RTC timer, ESP-IDF esp32c3 rtc_time.c rtc_time_get.
func rtcTicks() uint64 {
	esp.RTC_CNTL.SetTIME_UPDATE(1)
	return uint64(esp.RTC_CNTL.GetTIME_HIGH0_TIMER_VALUE0_HIGH())<<32 | uint64(esp.RTC_CNTL.GetTIME_LOW0())
}

// slowClockHz measures the RTC slow clock against the crystal, ESP-IDF
// esp32c3 rtc_time.c rtc_clk_cal_internal.
func slowClockHz() uint64 {
	esp.SYSTEM.PERIP_CLK_EN0.SetBits(esp.SYSTEM_PERIP_CLK_EN0_TIMERGROUP_CLK_EN)
	t := esp.TIMG0
	t.SetRTCCALICFG_RTC_CALI_CLK_SEL(0)
	t.SetRTCCALICFG_RTC_CALI_START_CYCLING(0)
	t.SetRTCCALICFG_RTC_CALI_MAX(slowCalCycles)
	t.SetRTCCALICFG2_RTC_CALI_TIMEOUT_THRES(slowCalCycles << 10)
	t.SetRTCCALICFG_RTC_CALI_START(0)
	t.SetRTCCALICFG_RTC_CALI_START(1)

	var cal uint32
	for {
		if t.GetRTCCALICFG_RTC_CALI_RDY() != 0 {
			cal = t.GetRTCCALICFG1_RTC_CALI_VALUE()
			break
		}
		if t.GetRTCCALICFG2_RTC_CALI_TIMEOUT() != 0 {
			break
		}
	}
	t.SetRTCCALICFG_RTC_CALI_START(0)

	if cal == 0 {
		return slowClockDefault
	}
	return uint64(xtalHz) * slowCalCycles / uint64(cal)
}
