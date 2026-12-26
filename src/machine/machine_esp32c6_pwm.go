//go:build esp32c6

package machine

import "device/esp"

// LEDC on the ESP32-C6 has 4 timers and 6 low-speed channels. The clock comes
// from PCR and fade settings live in gamma RAM. See ESP-IDF hal/esp32c6/include/hal/ledc_ll.h.

// LEDC_LS_SIG_OUT0_IDX is from ESP-IDF soc/esp32c6/include/soc/gpio_sig_map.h.
const LEDC_LS_SIG_OUT0_IDX = 0

const ledcChannelsC6 = 6

var (
	PWM0 = &LEDCPWM{SigOutBase: LEDC_LS_SIG_OUT0_IDX, NumChannels: ledcChannelsC6, timerNum: 0}
	PWM1 = &LEDCPWM{SigOutBase: LEDC_LS_SIG_OUT0_IDX, NumChannels: ledcChannelsC6, timerNum: 1}
	PWM2 = &LEDCPWM{SigOutBase: LEDC_LS_SIG_OUT0_IDX, NumChannels: ledcChannelsC6, timerNum: 2}
	PWM3 = &LEDCPWM{SigOutBase: LEDC_LS_SIG_OUT0_IDX, NumChannels: ledcChannelsC6, timerNum: 3}
)

// enableClock turns the LEDC hardware on and picks the 80 MHz PLL clock.
func (pwm *LEDCPWM) enableClock() {
	// The reset clears every timer and channel, so it runs only once.
	if !ledcStarted {
		esp.PCR.SetLEDC_CONF_LEDC_CLK_EN(1)
		esp.PCR.SetLEDC_CONF_LEDC_RST_EN(1)
		esp.PCR.SetLEDC_CONF_LEDC_RST_EN(0)
		ledcStarted = true
	}
	esp.PCR.SetLEDC_SCLK_CONF_LEDC_SCLK_SEL(1)
	esp.PCR.SetLEDC_SCLK_CONF_LEDC_SCLK_EN(1)
	esp.LEDC.SetCONF_CLK_EN(1)
}

func (pwm *LEDCPWM) setTimerConf(dutyRes uint8, divReg uint32) {
	switch pwm.timerNum {
	case 0:
		esp.LEDC.TIMER[0].SetCONF_DUTY_RES(uint32(dutyRes))
		esp.LEDC.TIMER[0].SetCONF_CLK_DIV(divReg)
		esp.LEDC.TIMER[0].SetCONF_TICK_SEL(0)
		esp.LEDC.TIMER[0].SetCONF_PAUSE(0)
		esp.LEDC.TIMER[0].SetCONF_RST(1)
		esp.LEDC.TIMER[0].SetCONF_RST(0)
		esp.LEDC.TIMER[0].SetCONF_PARA_UP(1)
	case 1:
		esp.LEDC.TIMER[1].SetCONF_DUTY_RES(uint32(dutyRes))
		esp.LEDC.TIMER[1].SetCONF_CLK_DIV(divReg)
		esp.LEDC.TIMER[1].SetCONF_TICK_SEL(0)
		esp.LEDC.TIMER[1].SetCONF_PAUSE(0)
		esp.LEDC.TIMER[1].SetCONF_RST(1)
		esp.LEDC.TIMER[1].SetCONF_RST(0)
		esp.LEDC.TIMER[1].SetCONF_PARA_UP(1)
	case 2:
		esp.LEDC.TIMER[2].SetCONF_DUTY_RES(uint32(dutyRes))
		esp.LEDC.TIMER[2].SetCONF_CLK_DIV(divReg)
		esp.LEDC.TIMER[2].SetCONF_TICK_SEL(0)
		esp.LEDC.TIMER[2].SetCONF_PAUSE(0)
		esp.LEDC.TIMER[2].SetCONF_RST(1)
		esp.LEDC.TIMER[2].SetCONF_RST(0)
		esp.LEDC.TIMER[2].SetCONF_PARA_UP(1)
	case 3:
		esp.LEDC.TIMER[3].SetCONF_DUTY_RES(uint32(dutyRes))
		esp.LEDC.TIMER[3].SetCONF_CLK_DIV(divReg)
		esp.LEDC.TIMER[3].SetCONF_TICK_SEL(0)
		esp.LEDC.TIMER[3].SetCONF_PAUSE(0)
		esp.LEDC.TIMER[3].SetCONF_RST(1)
		esp.LEDC.TIMER[3].SetCONF_RST(0)
		esp.LEDC.TIMER[3].SetCONF_PARA_UP(1)
	}
}

// ledcGammaSync waits for gamma RAM writes to cross clock domains.
// ESP-IDF ledc_ll_set_fade_param_range waits 5 us.
func ledcGammaSync() {
	end := nanotime() + 5000
	for nanotime() < end {
	}
}

// chanDisable stops a channel from driving its pin.
func chanDisable(ch uint8) {
	switch ch {
	case 0:
		esp.LEDC.CH[0].SetCONF0_SIG_OUT_EN(0)
		esp.LEDC.CH[0].SetCONF0_PARA_UP(1)
	case 1:
		esp.LEDC.CH[1].SetCONF0_SIG_OUT_EN(0)
		esp.LEDC.CH[1].SetCONF0_PARA_UP(1)
	case 2:
		esp.LEDC.CH[2].SetCONF0_SIG_OUT_EN(0)
		esp.LEDC.CH[2].SetCONF0_PARA_UP(1)
	case 3:
		esp.LEDC.CH[3].SetCONF0_SIG_OUT_EN(0)
		esp.LEDC.CH[3].SetCONF0_PARA_UP(1)
	case 4:
		esp.LEDC.CH[4].SetCONF0_SIG_OUT_EN(0)
		esp.LEDC.CH[4].SetCONF0_PARA_UP(1)
	case 5:
		esp.LEDC.CH[5].SetCONF0_SIG_OUT_EN(0)
		esp.LEDC.CH[5].SetCONF0_PARA_UP(1)
	}
}

// chanOp sets up a channel or changes its duty.
// Init writes one gamma entry with no fade steps, as ESP-IDF ledc_duty_config does.
func (pwm *LEDCPWM) chanOp(ch uint8, op ledcChanOp, duty uint32) {
	switch ch {
	case 0:
		switch op {
		case ledcChanOpInit:
			esp.LEDC.CH[0].SetCONF0_TIMER_SEL(uint32(pwm.timerNum))
			esp.LEDC.CH[0].SetCONF0_IDLE_LV(0)
			esp.LEDC.CH[0].SetHPOINT(0)
			esp.LEDC.CH[0].SetDUTY(0)
			esp.LEDC.SetCH0_GAMMA_WR_ADDR_CH_GAMMA_WR_ADDR(0)
			ledcGammaSync()
			esp.LEDC.SetCH0_GAMMA_WR_CH_GAMMA_DUTY_INC(1)
			esp.LEDC.SetCH0_GAMMA_WR_CH_GAMMA_DUTY_CYCLE(1)
			esp.LEDC.SetCH0_GAMMA_WR_CH_GAMMA_SCALE(0)
			esp.LEDC.SetCH0_GAMMA_WR_CH_GAMMA_DUTY_NUM(0)
			esp.LEDC.SetCH0_GAMMA_WR_ADDR_CH_GAMMA_WR_ADDR(0)
			ledcGammaSync()
			esp.LEDC.SetCH_GAMMA_CONF_CH_GAMMA_ENTRY_NUM(0, 1)
			esp.LEDC.CH[0].SetCONF1_DUTY_START(1)
			esp.LEDC.CH[0].SetCONF0_SIG_OUT_EN(1)
			esp.LEDC.CH[0].SetCONF0_PARA_UP(1)
		case ledcChanOpSetDuty:
			esp.LEDC.CH[0].SetDUTY(duty)
			esp.LEDC.CH[0].SetCONF1_DUTY_START(1)
			esp.LEDC.CH[0].SetCONF0_SIG_OUT_EN(1)
			esp.LEDC.CH[0].SetCONF0_PARA_UP(1)
		}
	case 1:
		switch op {
		case ledcChanOpInit:
			esp.LEDC.CH[1].SetCONF0_TIMER_SEL(uint32(pwm.timerNum))
			esp.LEDC.CH[1].SetCONF0_IDLE_LV(0)
			esp.LEDC.CH[1].SetHPOINT(0)
			esp.LEDC.CH[1].SetDUTY(0)
			esp.LEDC.SetCH1_GAMMA_WR_ADDR_CH_GAMMA_WR_ADDR(0)
			ledcGammaSync()
			esp.LEDC.SetCH1_GAMMA_WR_CH_GAMMA_DUTY_INC(1)
			esp.LEDC.SetCH1_GAMMA_WR_CH_GAMMA_DUTY_CYCLE(1)
			esp.LEDC.SetCH1_GAMMA_WR_CH_GAMMA_SCALE(0)
			esp.LEDC.SetCH1_GAMMA_WR_CH_GAMMA_DUTY_NUM(0)
			esp.LEDC.SetCH1_GAMMA_WR_ADDR_CH_GAMMA_WR_ADDR(0)
			ledcGammaSync()
			esp.LEDC.SetCH_GAMMA_CONF_CH_GAMMA_ENTRY_NUM(1, 1)
			esp.LEDC.CH[1].SetCONF1_DUTY_START(1)
			esp.LEDC.CH[1].SetCONF0_SIG_OUT_EN(1)
			esp.LEDC.CH[1].SetCONF0_PARA_UP(1)
		case ledcChanOpSetDuty:
			esp.LEDC.CH[1].SetDUTY(duty)
			esp.LEDC.CH[1].SetCONF1_DUTY_START(1)
			esp.LEDC.CH[1].SetCONF0_SIG_OUT_EN(1)
			esp.LEDC.CH[1].SetCONF0_PARA_UP(1)
		}
	case 2:
		switch op {
		case ledcChanOpInit:
			esp.LEDC.CH[2].SetCONF0_TIMER_SEL(uint32(pwm.timerNum))
			esp.LEDC.CH[2].SetCONF0_IDLE_LV(0)
			esp.LEDC.CH[2].SetHPOINT(0)
			esp.LEDC.CH[2].SetDUTY(0)
			esp.LEDC.SetCH2_GAMMA_WR_ADDR_CH_GAMMA_WR_ADDR(0)
			ledcGammaSync()
			esp.LEDC.SetCH2_GAMMA_WR_CH_GAMMA_DUTY_INC(1)
			esp.LEDC.SetCH2_GAMMA_WR_CH_GAMMA_DUTY_CYCLE(1)
			esp.LEDC.SetCH2_GAMMA_WR_CH_GAMMA_SCALE(0)
			esp.LEDC.SetCH2_GAMMA_WR_CH_GAMMA_DUTY_NUM(0)
			esp.LEDC.SetCH2_GAMMA_WR_ADDR_CH_GAMMA_WR_ADDR(0)
			ledcGammaSync()
			esp.LEDC.SetCH_GAMMA_CONF_CH_GAMMA_ENTRY_NUM(2, 1)
			esp.LEDC.CH[2].SetCONF1_DUTY_START(1)
			esp.LEDC.CH[2].SetCONF0_SIG_OUT_EN(1)
			esp.LEDC.CH[2].SetCONF0_PARA_UP(1)
		case ledcChanOpSetDuty:
			esp.LEDC.CH[2].SetDUTY(duty)
			esp.LEDC.CH[2].SetCONF1_DUTY_START(1)
			esp.LEDC.CH[2].SetCONF0_SIG_OUT_EN(1)
			esp.LEDC.CH[2].SetCONF0_PARA_UP(1)
		}
	case 3:
		switch op {
		case ledcChanOpInit:
			esp.LEDC.CH[3].SetCONF0_TIMER_SEL(uint32(pwm.timerNum))
			esp.LEDC.CH[3].SetCONF0_IDLE_LV(0)
			esp.LEDC.CH[3].SetHPOINT(0)
			esp.LEDC.CH[3].SetDUTY(0)
			esp.LEDC.SetCH3_GAMMA_WR_ADDR_CH_GAMMA_WR_ADDR(0)
			ledcGammaSync()
			esp.LEDC.SetCH3_GAMMA_WR_CH_GAMMA_DUTY_INC(1)
			esp.LEDC.SetCH3_GAMMA_WR_CH_GAMMA_DUTY_CYCLE(1)
			esp.LEDC.SetCH3_GAMMA_WR_CH_GAMMA_SCALE(0)
			esp.LEDC.SetCH3_GAMMA_WR_CH_GAMMA_DUTY_NUM(0)
			esp.LEDC.SetCH3_GAMMA_WR_ADDR_CH_GAMMA_WR_ADDR(0)
			ledcGammaSync()
			esp.LEDC.SetCH_GAMMA_CONF_CH_GAMMA_ENTRY_NUM(3, 1)
			esp.LEDC.CH[3].SetCONF1_DUTY_START(1)
			esp.LEDC.CH[3].SetCONF0_SIG_OUT_EN(1)
			esp.LEDC.CH[3].SetCONF0_PARA_UP(1)
		case ledcChanOpSetDuty:
			esp.LEDC.CH[3].SetDUTY(duty)
			esp.LEDC.CH[3].SetCONF1_DUTY_START(1)
			esp.LEDC.CH[3].SetCONF0_SIG_OUT_EN(1)
			esp.LEDC.CH[3].SetCONF0_PARA_UP(1)
		}
	case 4:
		switch op {
		case ledcChanOpInit:
			esp.LEDC.CH[4].SetCONF0_TIMER_SEL(uint32(pwm.timerNum))
			esp.LEDC.CH[4].SetCONF0_IDLE_LV(0)
			esp.LEDC.CH[4].SetHPOINT(0)
			esp.LEDC.CH[4].SetDUTY(0)
			esp.LEDC.SetCH4_GAMMA_WR_ADDR_CH_GAMMA_WR_ADDR(0)
			ledcGammaSync()
			esp.LEDC.SetCH4_GAMMA_WR_CH_GAMMA_DUTY_INC(1)
			esp.LEDC.SetCH4_GAMMA_WR_CH_GAMMA_DUTY_CYCLE(1)
			esp.LEDC.SetCH4_GAMMA_WR_CH_GAMMA_SCALE(0)
			esp.LEDC.SetCH4_GAMMA_WR_CH_GAMMA_DUTY_NUM(0)
			esp.LEDC.SetCH4_GAMMA_WR_ADDR_CH_GAMMA_WR_ADDR(0)
			ledcGammaSync()
			esp.LEDC.SetCH_GAMMA_CONF_CH_GAMMA_ENTRY_NUM(4, 1)
			esp.LEDC.CH[4].SetCONF1_DUTY_START(1)
			esp.LEDC.CH[4].SetCONF0_SIG_OUT_EN(1)
			esp.LEDC.CH[4].SetCONF0_PARA_UP(1)
		case ledcChanOpSetDuty:
			esp.LEDC.CH[4].SetDUTY(duty)
			esp.LEDC.CH[4].SetCONF1_DUTY_START(1)
			esp.LEDC.CH[4].SetCONF0_SIG_OUT_EN(1)
			esp.LEDC.CH[4].SetCONF0_PARA_UP(1)
		}
	case 5:
		switch op {
		case ledcChanOpInit:
			esp.LEDC.CH[5].SetCONF0_TIMER_SEL(uint32(pwm.timerNum))
			esp.LEDC.CH[5].SetCONF0_IDLE_LV(0)
			esp.LEDC.CH[5].SetHPOINT(0)
			esp.LEDC.CH[5].SetDUTY(0)
			esp.LEDC.SetCH5_GAMMA_WR_ADDR_CH_GAMMA_WR_ADDR(0)
			ledcGammaSync()
			esp.LEDC.SetCH5_GAMMA_WR_CH_GAMMA_DUTY_INC(1)
			esp.LEDC.SetCH5_GAMMA_WR_CH_GAMMA_DUTY_CYCLE(1)
			esp.LEDC.SetCH5_GAMMA_WR_CH_GAMMA_SCALE(0)
			esp.LEDC.SetCH5_GAMMA_WR_CH_GAMMA_DUTY_NUM(0)
			esp.LEDC.SetCH5_GAMMA_WR_ADDR_CH_GAMMA_WR_ADDR(0)
			ledcGammaSync()
			esp.LEDC.SetCH_GAMMA_CONF_CH_GAMMA_ENTRY_NUM(5, 1)
			esp.LEDC.CH[5].SetCONF1_DUTY_START(1)
			esp.LEDC.CH[5].SetCONF0_SIG_OUT_EN(1)
			esp.LEDC.CH[5].SetCONF0_PARA_UP(1)
		case ledcChanOpSetDuty:
			esp.LEDC.CH[5].SetDUTY(duty)
			esp.LEDC.CH[5].SetCONF1_DUTY_START(1)
			esp.LEDC.CH[5].SetCONF0_SIG_OUT_EN(1)
			esp.LEDC.CH[5].SetCONF0_PARA_UP(1)
		}
	}
}
