//go:build esp32c6

package deepsleep

import (
	"device/esp"
	"machine"
	"runtime/volatile"
	"unsafe"
)

const (
	lpPinCount = 8

	// ESP-IDF esp32c6 pmu_param.h deep sleep defaults.
	lpDbgAtten = 12
	lpDbias    = 23

	hpWaitTimerPos = esp.PMU_POWER_WAIT_TIMER0_DG_HP_WAIT_TIMER_Pos
	lpWaitTimerPos = esp.PMU_POWER_WAIT_TIMER1_DG_LP_WAIT_TIMER_Pos

	padMCUSel = esp.LP_IO_GPIO_MCU_SEL_Msk
	padIE     = esp.LP_IO_GPIO_FUN_IE
	padWPU    = esp.LP_IO_GPIO_FUN_WPU
	padWPD    = esp.LP_IO_GPIO_FUN_WPD

	// ESP-IDF esp32c6 regi2c_dig_reg.h.
	i2cDigReg  = 0x6D
	i2cAnaBase = 0x600AF800
)

// regulatorInit lets the PMU drive the regulators, ESP-IDF esp32c6 pmu_init.c.
func regulatorInit() {
	esp.MODEM_LPCON.SetCLK_CONF_CLK_I2C_MST_EN(1)
	regi2cWriteMask(i2cDigReg, 5, 7, 7, 1)
	regi2cWriteMask(i2cDigReg, 7, 7, 7, 1)
	regi2cWriteMask(i2cDigReg, 13, 2, 2, 0)
	regi2cWriteMask(i2cDigReg, 13, 3, 3, 0)
}

// regi2cWriteMask writes bits msb to lsb of an analog register, ESP-IDF
// esp_hal_regi2c esp32c6 regi2c_impl.c _regi2c_impl_write_mask.
func regi2cWriteMask(block, reg, msb, lsb, data uint8) {
	ctrl := (*volatile.Register32)(unsafe.Pointer(uintptr(i2cAnaBase)))
	conf1 := (*volatile.Register32)(unsafe.Pointer(uintptr(i2cAnaBase + 0x1C)))
	const busy = 1 << 25

	conf1.Set(^uint32(1<<10) & 0xFFFFFF)
	for ctrl.Get()&busy != 0 {
	}
	cmd := uint32(block) | uint32(reg)<<8
	ctrl.Set(cmd)
	for ctrl.Get()&busy != 0 {
	}
	mask := uint32(1)<<(msb-lsb+1) - 1
	v := (ctrl.Get()>>16)&0xFF&^(mask<<lsb) | (uint32(data)&mask)<<lsb
	ctrl.Set(cmd | 1<<24 | v<<16)
	for ctrl.Get()&busy != 0 {
	}
}

func lpIOClockEnable() {
	esp.LP_PERI.SetCLK_EN_LP_IO_CK_EN(1)
}

// lpPad returns the LP_IO GPIOn register of an LP pin.
func lpPad(pin machine.Pin) *volatile.Register32 {
	return (*volatile.Register32)(unsafe.Add(unsafe.Pointer(&esp.LP_IO.GPIO0), uintptr(pin)*4))
}

func timerGroupClockEnable() {
	esp.PCR.TIMERGROUP[0].SetCONF_CLK_EN(1)
}
