//go:build esp32c5

package machine

import (
	"device/esp"
	"runtime/volatile"
	"unsafe"
)

// LEDC on the ESP32-C5 has 4 timers and 6 low-speed channels. The clock comes
// from PCR and fade settings live in the gamma RAM.
// See ESP-IDF hal/esp32c5/include/hal/ledc_ll.h.

// LEDC_LS_SIG_OUT0_IDX is from ESP-IDF soc/esp32c5/include/soc/gpio_sig_map.h.
const LEDC_LS_SIG_OUT0_IDX = 0

const ledcChannelsC5 = 6

var (
	PWM0 = &LEDCPWM{SigOutBase: LEDC_LS_SIG_OUT0_IDX, NumChannels: ledcChannelsC5, timerNum: 0}
	PWM1 = &LEDCPWM{SigOutBase: LEDC_LS_SIG_OUT0_IDX, NumChannels: ledcChannelsC5, timerNum: 1}
	PWM2 = &LEDCPWM{SigOutBase: LEDC_LS_SIG_OUT0_IDX, NumChannels: ledcChannelsC5, timerNum: 2}
	PWM3 = &LEDCPWM{SigOutBase: LEDC_LS_SIG_OUT0_IDX, NumChannels: ledcChannelsC5, timerNum: 3}
)

// ledcGammaRAM is LEDC_GAMMA_RAM in ESP-IDF soc/esp32c5/ld/esp32c5.peripherals.ld.
// Each channel has 16 entries of 4 bytes.
const ledcGammaRAM = 0x60007400

// enableClock turns the LEDC hardware on and picks the 80 MHz PLL clock.
func (pwm *LEDCPWM) enableClock() {
	// The reset clears every timer and channel, so it runs only once.
	if !ledcStarted {
		esp.PCR.SetLEDC_CONF_LEDC_CLK_EN(1)
		esp.PCR.SetLEDC_CONF_LEDC_RST_EN(1)
		esp.PCR.SetLEDC_CONF_LEDC_RST_EN(0)
		esp.PCR.SetLEDC_PD_CTRL_LEDC_MEM_FORCE_PD(0)
		ledcStarted = true
	}
	// The ROM leaves the PLL_F80M clock gate off. See ESP-IDF hal/esp32c5/include/hal/clk_gate_ll.h.
	esp.PCR.SetPLL_DIV_CLK_EN_PLL_80M_CLK_EN(1)
	esp.PCR.SetLEDC_SCLK_CONF_LEDC_SCLK_SEL(2) // PLL_F80M
	esp.PCR.SetLEDC_SCLK_CONF_LEDC_SCLK_EN(1)
	esp.LEDC.SetCONF_CLK_EN(1)
}

func (pwm *LEDCPWM) setTimerConf(dutyRes uint8, divReg uint32) {
	t := &esp.LEDC.TIMER[pwm.timerNum]
	t.SetCONF_DUTY_RES(uint32(dutyRes))
	t.SetCONF_CLK_DIV(divReg)
	t.SetCONF_TICK_SEL(0)
	t.SetCONF_PAUSE(0)
	t.SetCONF_RST(1)
	t.SetCONF_RST(0)
	t.SetCONF_PARA_UP(1)
}

// chanDisable stops a channel from driving its pin.
func chanDisable(ch uint8) {
	c := &esp.LEDC.CH[ch]
	c.SetCONF0_SIG_OUT_EN(0)
	c.SetCONF0_PARA_UP(1)
}

// chanOp sets up a channel or changes its duty.
// Init writes one gamma entry with no fade steps, as ESP-IDF ledc_duty_config does.
func (pwm *LEDCPWM) chanOp(ch uint8, op ledcChanOp, duty uint32) {
	c := &esp.LEDC.CH[ch]
	switch op {
	case ledcChanOpInit:
		c.SetCONF0_TIMER_SEL(uint32(pwm.timerNum))
		c.SetCONF0_IDLE_LV(0)
		c.SetHPOINT(0)
		c.SetDUTY(0)
		// Entry 0: duty_inc 1, duty_cycle 1, scale 0, duty_num 0.
		entry := (*volatile.Register32)(unsafe.Pointer(uintptr(ledcGammaRAM + uint32(ch)*64)))
		entry.Set(1 | 1<<1)
		gammaConf := (*volatile.Register32)(unsafe.Add(unsafe.Pointer(&esp.LEDC.CH0_GAMMA_CONF), uintptr(ch)*4))
		gammaConf.Set(1 << esp.LEDC_CH_GAMMA_CONF_CH_GAMMA_ENTRY_NUM_Pos)
		c.SetCONF1_DUTY_START(1)
		c.SetCONF0_SIG_OUT_EN(1)
		c.SetCONF0_PARA_UP(1)
	case ledcChanOpSetDuty:
		c.SetDUTY(duty)
		c.SetCONF1_DUTY_START(1)
		c.SetCONF0_SIG_OUT_EN(1)
		c.SetCONF0_PARA_UP(1)
	}
}
