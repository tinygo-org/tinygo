//go:build esp32c3 || esp32s3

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
	xtalHz           = 40_000_000
	slowCalCycles    = 1024
	slowClockDefault = 136_000

	// ESP-IDF esp32c3 and esp32s3 rtc.h.
	rtcTimerTrigEn = 1 << 3
)

var (
	sleepTime time.Duration

	retained = [RetainedCount]*volatile.Register32{&esp.RTC_CNTL.STORE2, &esp.RTC_CNTL.STORE3}
)

// WakeAfter sets the timer to wake the chip d after Sleep is called. Zero
// turns the timer off.
func WakeAfter(d time.Duration) error {
	if d < 0 {
		return ErrDuration
	}
	sleepTime = d
	return nil
}

// Sleep powers the chip down until a wake source fires. The wake is a reset.
// Sleep does not return, if the chip rejects the sleep it resets.
func Sleep() error {
	r := esp.RTC_CNTL

	wake := preparePins()
	if sleepTime > 0 {
		target := rtcTicks() + durationTicks(sleepTime, slowClockHz())
		r.INT_CLR.Set(esp.RTC_CNTL_INT_CLR_MAIN_TIMER)
		r.SLP_TIMER0.Set(uint32(target))
		r.SLP_TIMER1.Set(uint32(target>>32)&0xFFFF | esp.RTC_CNTL_SLP_TIMER1_MAIN_TIMER_ALARM_EN)
		wake |= rtcTimerTrigEn
	}

	powerDown()

	// Wake waits for deep sleep, ESP-IDF rtc_sleep.c rtc_sleep_low_init.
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

	// ESP-IDF rtc_sleep.c rtc_sleep_start.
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

// rtcTicks reads the 48 bit RTC timer, ESP-IDF rtc_time.c rtc_time_get.
func rtcTicks() uint64 {
	esp.RTC_CNTL.SetTIME_UPDATE(1)
	return uint64(esp.RTC_CNTL.GetTIME_HIGH0_TIMER_VALUE0_HIGH())<<32 | uint64(esp.RTC_CNTL.GetTIME_LOW0())
}

// slowClockHz measures the RTC slow clock against the crystal, ESP-IDF
// rtc_time.c rtc_clk_cal_internal.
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
