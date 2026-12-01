//go:build esp32s3

package machine

import "device/esp"

// LEDC PWM for ESP32-S3: 4 timers (PWM0–PWM3), 8 channels per timer; each timer has its own frequency.
// Range: frequency from a few Hz up to ~40 MHz (at 1-bit resolution); duty resolution 1–15 bits
// (higher frequency gives lower resolution). Clock source: APB 80 MHz. Low-speed mode only.
// Duty must not equal 2^resolution (overflow risk). See ESP-IDF LEDC driver, TRM LED PWM Controller.

// GPIO matrix output signal indices for LEDC (soc/gpio_sig_map.h)
const (
	LEDC_LS_SIG_OUT0_IDX = 73
)

const ledcChannelsS3 = 8

var (
	PWM0 = &LEDCPWM{SigOutBase: LEDC_LS_SIG_OUT0_IDX, NumChannels: ledcChannelsS3, timerNum: 0}
	PWM1 = &LEDCPWM{SigOutBase: LEDC_LS_SIG_OUT0_IDX, NumChannels: ledcChannelsS3, timerNum: 1}
	PWM2 = &LEDCPWM{SigOutBase: LEDC_LS_SIG_OUT0_IDX, NumChannels: ledcChannelsS3, timerNum: 2}
	PWM3 = &LEDCPWM{SigOutBase: LEDC_LS_SIG_OUT0_IDX, NumChannels: ledcChannelsS3, timerNum: 3}
)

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
	case 6:
		esp.LEDC.CH[6].SetCONF0_SIG_OUT_EN(0)
		esp.LEDC.CH[6].SetCONF0_PARA_UP(1)
	case 7:
		esp.LEDC.CH[7].SetCONF0_SIG_OUT_EN(0)
		esp.LEDC.CH[7].SetCONF0_PARA_UP(1)
	}
}

// chanOp implements LEDC low-speed channel ops for ESP32-S3 (channels 0–7).
// DUTY_NUM is 0 so a new DUTY_START is not dropped (see machine_esp32_pwm.go).
// Two Set calls within about 100 ns can still both be dropped.
func (pwm *LEDCPWM) chanOp(ch uint8, op ledcChanOp, duty uint32) {
	switch ch {
	case 0:
		switch op {
		case ledcChanOpInit:
			esp.LEDC.CH[0].SetCONF0_TIMER_SEL(uint32(pwm.timerNum))
			esp.LEDC.CH[0].SetCONF0_SIG_OUT_EN(1)
			esp.LEDC.CH[0].SetCONF0_IDLE_LV(0)
			esp.LEDC.CH[0].SetHPOINT(0)
			esp.LEDC.CH[0].SetDUTY(0)
			esp.LEDC.CH[0].SetCONF1_DUTY_CYCLE(0)
			esp.LEDC.CH[0].SetCONF1_DUTY_NUM(0)
			esp.LEDC.CH[0].SetCONF1_DUTY_INC(1)
			esp.LEDC.CH[0].SetCONF1_DUTY_START(1)
			esp.LEDC.CH[0].SetCONF0_PARA_UP(1)
		case ledcChanOpSetDuty:
			esp.LEDC.CH[0].SetDUTY(duty)
			esp.LEDC.CH[0].SetCONF1_DUTY_CYCLE(0)
			esp.LEDC.CH[0].SetCONF1_DUTY_NUM(0)
			esp.LEDC.CH[0].SetCONF1_DUTY_INC(1)
			esp.LEDC.CH[0].SetCONF1_DUTY_START(1)
			esp.LEDC.CH[0].SetCONF0_SIG_OUT_EN(1)
			esp.LEDC.CH[0].SetCONF0_PARA_UP(1)
		}
	case 1:
		switch op {
		case ledcChanOpInit:
			esp.LEDC.CH[1].SetCONF0_TIMER_SEL(uint32(pwm.timerNum))
			esp.LEDC.CH[1].SetCONF0_SIG_OUT_EN(1)
			esp.LEDC.CH[1].SetCONF0_IDLE_LV(0)
			esp.LEDC.CH[1].SetHPOINT(0)
			esp.LEDC.CH[1].SetDUTY(0)
			esp.LEDC.CH[1].SetCONF1_DUTY_CYCLE(0)
			esp.LEDC.CH[1].SetCONF1_DUTY_NUM(0)
			esp.LEDC.CH[1].SetCONF1_DUTY_INC(1)
			esp.LEDC.CH[1].SetCONF1_DUTY_START(1)
			esp.LEDC.CH[1].SetCONF0_PARA_UP(1)
		case ledcChanOpSetDuty:
			esp.LEDC.CH[1].SetDUTY(duty)
			esp.LEDC.CH[1].SetCONF1_DUTY_CYCLE(0)
			esp.LEDC.CH[1].SetCONF1_DUTY_NUM(0)
			esp.LEDC.CH[1].SetCONF1_DUTY_INC(1)
			esp.LEDC.CH[1].SetCONF1_DUTY_START(1)
			esp.LEDC.CH[1].SetCONF0_SIG_OUT_EN(1)
			esp.LEDC.CH[1].SetCONF0_PARA_UP(1)
		}
	case 2:
		switch op {
		case ledcChanOpInit:
			esp.LEDC.CH[2].SetCONF0_TIMER_SEL(uint32(pwm.timerNum))
			esp.LEDC.CH[2].SetCONF0_SIG_OUT_EN(1)
			esp.LEDC.CH[2].SetCONF0_IDLE_LV(0)
			esp.LEDC.CH[2].SetHPOINT(0)
			esp.LEDC.CH[2].SetDUTY(0)
			esp.LEDC.CH[2].SetCONF1_DUTY_CYCLE(0)
			esp.LEDC.CH[2].SetCONF1_DUTY_NUM(0)
			esp.LEDC.CH[2].SetCONF1_DUTY_INC(1)
			esp.LEDC.CH[2].SetCONF1_DUTY_START(1)
			esp.LEDC.CH[2].SetCONF0_PARA_UP(1)
		case ledcChanOpSetDuty:
			esp.LEDC.CH[2].SetDUTY(duty)
			esp.LEDC.CH[2].SetCONF1_DUTY_CYCLE(0)
			esp.LEDC.CH[2].SetCONF1_DUTY_NUM(0)
			esp.LEDC.CH[2].SetCONF1_DUTY_INC(1)
			esp.LEDC.CH[2].SetCONF1_DUTY_START(1)
			esp.LEDC.CH[2].SetCONF0_SIG_OUT_EN(1)
			esp.LEDC.CH[2].SetCONF0_PARA_UP(1)
		}
	case 3:
		switch op {
		case ledcChanOpInit:
			esp.LEDC.CH[3].SetCONF0_TIMER_SEL(uint32(pwm.timerNum))
			esp.LEDC.CH[3].SetCONF0_SIG_OUT_EN(1)
			esp.LEDC.CH[3].SetCONF0_IDLE_LV(0)
			esp.LEDC.CH[3].SetHPOINT(0)
			esp.LEDC.CH[3].SetDUTY(0)
			esp.LEDC.CH[3].SetCONF1_DUTY_CYCLE(0)
			esp.LEDC.CH[3].SetCONF1_DUTY_NUM(0)
			esp.LEDC.CH[3].SetCONF1_DUTY_INC(1)
			esp.LEDC.CH[3].SetCONF1_DUTY_START(1)
			esp.LEDC.CH[3].SetCONF0_PARA_UP(1)
		case ledcChanOpSetDuty:
			esp.LEDC.CH[3].SetDUTY(duty)
			esp.LEDC.CH[3].SetCONF1_DUTY_CYCLE(0)
			esp.LEDC.CH[3].SetCONF1_DUTY_NUM(0)
			esp.LEDC.CH[3].SetCONF1_DUTY_INC(1)
			esp.LEDC.CH[3].SetCONF1_DUTY_START(1)
			esp.LEDC.CH[3].SetCONF0_SIG_OUT_EN(1)
			esp.LEDC.CH[3].SetCONF0_PARA_UP(1)
		}
	case 4:
		switch op {
		case ledcChanOpInit:
			esp.LEDC.CH[4].SetCONF0_TIMER_SEL(uint32(pwm.timerNum))
			esp.LEDC.CH[4].SetCONF0_SIG_OUT_EN(1)
			esp.LEDC.CH[4].SetCONF0_IDLE_LV(0)
			esp.LEDC.CH[4].SetHPOINT(0)
			esp.LEDC.CH[4].SetDUTY(0)
			esp.LEDC.CH[4].SetCONF1_DUTY_CYCLE(0)
			esp.LEDC.CH[4].SetCONF1_DUTY_NUM(0)
			esp.LEDC.CH[4].SetCONF1_DUTY_INC(1)
			esp.LEDC.CH[4].SetCONF1_DUTY_START(1)
			esp.LEDC.CH[4].SetCONF0_PARA_UP(1)
		case ledcChanOpSetDuty:
			esp.LEDC.CH[4].SetDUTY(duty)
			esp.LEDC.CH[4].SetCONF1_DUTY_CYCLE(0)
			esp.LEDC.CH[4].SetCONF1_DUTY_NUM(0)
			esp.LEDC.CH[4].SetCONF1_DUTY_INC(1)
			esp.LEDC.CH[4].SetCONF1_DUTY_START(1)
			esp.LEDC.CH[4].SetCONF0_SIG_OUT_EN(1)
			esp.LEDC.CH[4].SetCONF0_PARA_UP(1)
		}
	case 5:
		switch op {
		case ledcChanOpInit:
			esp.LEDC.CH[5].SetCONF0_TIMER_SEL(uint32(pwm.timerNum))
			esp.LEDC.CH[5].SetCONF0_SIG_OUT_EN(1)
			esp.LEDC.CH[5].SetCONF0_IDLE_LV(0)
			esp.LEDC.CH[5].SetHPOINT(0)
			esp.LEDC.CH[5].SetDUTY(0)
			esp.LEDC.CH[5].SetCONF1_DUTY_CYCLE(0)
			esp.LEDC.CH[5].SetCONF1_DUTY_NUM(0)
			esp.LEDC.CH[5].SetCONF1_DUTY_INC(1)
			esp.LEDC.CH[5].SetCONF1_DUTY_START(1)
			esp.LEDC.CH[5].SetCONF0_PARA_UP(1)
		case ledcChanOpSetDuty:
			esp.LEDC.CH[5].SetDUTY(duty)
			esp.LEDC.CH[5].SetCONF1_DUTY_CYCLE(0)
			esp.LEDC.CH[5].SetCONF1_DUTY_NUM(0)
			esp.LEDC.CH[5].SetCONF1_DUTY_INC(1)
			esp.LEDC.CH[5].SetCONF1_DUTY_START(1)
			esp.LEDC.CH[5].SetCONF0_SIG_OUT_EN(1)
			esp.LEDC.CH[5].SetCONF0_PARA_UP(1)
		}
	case 6:
		switch op {
		case ledcChanOpInit:
			esp.LEDC.CH[6].SetCONF0_TIMER_SEL(uint32(pwm.timerNum))
			esp.LEDC.CH[6].SetCONF0_SIG_OUT_EN(1)
			esp.LEDC.CH[6].SetCONF0_IDLE_LV(0)
			esp.LEDC.CH[6].SetHPOINT(0)
			esp.LEDC.CH[6].SetDUTY(0)
			esp.LEDC.CH[6].SetCONF1_DUTY_CYCLE(0)
			esp.LEDC.CH[6].SetCONF1_DUTY_NUM(0)
			esp.LEDC.CH[6].SetCONF1_DUTY_INC(1)
			esp.LEDC.CH[6].SetCONF1_DUTY_START(1)
			esp.LEDC.CH[6].SetCONF0_PARA_UP(1)
		case ledcChanOpSetDuty:
			esp.LEDC.CH[6].SetDUTY(duty)
			esp.LEDC.CH[6].SetCONF1_DUTY_CYCLE(0)
			esp.LEDC.CH[6].SetCONF1_DUTY_NUM(0)
			esp.LEDC.CH[6].SetCONF1_DUTY_INC(1)
			esp.LEDC.CH[6].SetCONF1_DUTY_START(1)
			esp.LEDC.CH[6].SetCONF0_SIG_OUT_EN(1)
			esp.LEDC.CH[6].SetCONF0_PARA_UP(1)
		}
	case 7:
		switch op {
		case ledcChanOpInit:
			esp.LEDC.CH[7].SetCONF0_TIMER_SEL(uint32(pwm.timerNum))
			esp.LEDC.CH[7].SetCONF0_SIG_OUT_EN(1)
			esp.LEDC.CH[7].SetCONF0_IDLE_LV(0)
			esp.LEDC.CH[7].SetHPOINT(0)
			esp.LEDC.CH[7].SetDUTY(0)
			esp.LEDC.CH[7].SetCONF1_DUTY_CYCLE(0)
			esp.LEDC.CH[7].SetCONF1_DUTY_NUM(0)
			esp.LEDC.CH[7].SetCONF1_DUTY_INC(1)
			esp.LEDC.CH[7].SetCONF1_DUTY_START(1)
			esp.LEDC.CH[7].SetCONF0_PARA_UP(1)
		case ledcChanOpSetDuty:
			esp.LEDC.CH[7].SetDUTY(duty)
			esp.LEDC.CH[7].SetCONF1_DUTY_CYCLE(0)
			esp.LEDC.CH[7].SetCONF1_DUTY_NUM(0)
			esp.LEDC.CH[7].SetCONF1_DUTY_INC(1)
			esp.LEDC.CH[7].SetCONF1_DUTY_START(1)
			esp.LEDC.CH[7].SetCONF0_SIG_OUT_EN(1)
			esp.LEDC.CH[7].SetCONF0_PARA_UP(1)
		}
	}
}
