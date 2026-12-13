//go:build esp32c5

package deepsleep

import (
	"device/esp"
	"machine"
	"runtime/volatile"
	"unsafe"
)

const (
	lpPinCount = 7

	// ESP-IDF esp32c5 pmu_param.h deep sleep defaults.
	lpDbgAtten = 9
	lpDbias    = 15

	hpWaitTimerPos = esp.PMU_POWER_WAIT_TIMER0_DG_HP_PD_WAIT_TIMER_Pos
	lpWaitTimerPos = esp.PMU_POWER_WAIT_TIMER1_DG_LP_PD_WAIT_TIMER_Pos

	padMCUSel = esp.LP_IO_MUX_GPIO_MCU_SEL_Msk
	padIE     = esp.LP_IO_MUX_GPIO_FUN_IE
	padWPU    = esp.LP_IO_MUX_GPIO_FUN_WPU
	padWPD    = esp.LP_IO_MUX_GPIO_FUN_WPD
)

// ESP-IDF esp32c5 pmu_init.c makes no regulator writes.
func regulatorInit() {}

// lpIOClockEnable is ESP-IDF esp32c5 rtc_io_ll.h _rtcio_ll_enable_io_clock.
func lpIOClockEnable() {
	esp.LPPERI.SetCLK_EN_LP_IO_CK_EN(1)
	esp.LP_IO.SetCLOCK_GATE_CLK_EN(1)
}

// lpPad returns the LP_IO_MUX GPIOn register of an LP pin.
func lpPad(pin machine.Pin) *volatile.Register32 {
	return (*volatile.Register32)(unsafe.Add(unsafe.Pointer(&esp.LP_IO_MUX.GPIO0), uintptr(pin)*4))
}

func timerGroupClockEnable() {
	esp.PCR.TIMERGROUP[0].SetCONF_CLK_EN(1)
}
