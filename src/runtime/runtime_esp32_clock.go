//go:build esp32

package runtime

import (
	"device/esp"
)

const (
	xtalFreqMHz = 40
	pll320MHz   = 320

	dbias1V10 = 4 // RTC_CNTL_DBIAS_1V10, used while running from XTAL.
	dbias1V25 = 7 // RTC_CNTL_DBIAS_1V25, adjusted by the eFuse HP voltage field.

	// Internal I2C bus of the BBPLL, see ESP-IDF soc/regi2c_bbpll.h.
	i2cBBPLL         = 0x66
	i2cBBPLLHostID   = 4
	bbpllIRCalDelay  = 0
	bbpllIRCalExtCap = 1
	bbpllOCLRef      = 2
	bbpllOCDiv70     = 3
	bbpllOCEnbFcal   = 4
	bbpllOCDCur      = 5
	bbpllBBADCDSMP   = 9
	bbpllOCEnbVcon   = 10
	bbpllENDIV5      = 11
	bbpllBBADCCal70  = 12
)

// ROM functions and data defined in targets/esp32.ld.
//
//export rom_i2c_writeReg
func romI2CWriteReg(block, hostID, regAdd, data uint8)

//export ets_delay_us
func romDelayUs(us uint32)

//go:extern g_ticks_per_us_pro
var ticksPerUsPro uint32

//go:extern g_ticks_per_us_app
var ticksPerUsApp uint32

func setTicksPerUs(mhz uint32) {
	ticksPerUsPro = mhz
	ticksPerUsApp = mhz
}

func dbiasHighPerf() uint32 {
	return uint32(dbias1V25 - esp.EFUSE.GetBLK0_RDATA5_RD_VOL_LEVEL_HP_INV())
}

// initClock starts the CPU at 160MHz with the APB clock at 80MHz. It assumes a
// 40MHz XTAL and resets the BBPLL to 320MHz, because a watchdog or software
// reset at 240MHz leaves the BBPLL at 480MHz.
func initClock() {
	dbias := dbiasHighPerf()

	cpuToXTAL()
	esp.RTC_CNTL.SetREG_DIG_DBIAS_WAK(dbias)
	romDelayUs(3)
	bbpllConfigure(pll320MHz)
	romDelayUs(160)
	cpuToPLL(160, 1, dbias)
}

func cpuToXTAL() {
	setTicksPerUs(xtalFreqMHz)
	esp.APB_CTRL.SetSYSCLK_CONF_PRE_DIV_CNT(0)
	esp.APB_CTRL.XTAL_TICK_CONF.Set(xtalFreqMHz - 1)
	esp.RTC_CNTL.SetCLK_CONF_SOC_CLK_SEL(0)
	romDelayUs(5)
	esp.RTC_CNTL.SetREG_DIG_DBIAS_WAK(dbias1V10)
}

func cpuToPLL(mhz, cpuSel, dbias uint32) {
	esp.RTC_CNTL.SetREG_DIG_DBIAS_WAK(dbias)
	romDelayUs(3)
	esp.DPORT.SetCPU_PER_CONF_CPUPERIOD_SEL(cpuSel)
	esp.APB_CTRL.PLL_TICK_CONF.Set(79) // APB 80MHz divided by 80 gives 1MHz REF_TICK.
	esp.RTC_CNTL.SetCLK_CONF_SOC_CLK_SEL(esp.RTC_CNTL_CLK_CONF_SOC_CLK_SEL_PLL)
	setTicksPerUs(mhz)
	romDelayUs(30)
}

func bbpllConfigure(pllMHz uint32) {
	// BBPLL reset values, see ESP-IDF clk_ll_bbpll_enable.
	romI2CWriteReg(i2cBBPLL, i2cBBPLLHostID, bbpllIRCalDelay, 0x18)
	romI2CWriteReg(i2cBBPLL, i2cBBPLLHostID, bbpllIRCalExtCap, 0x20)
	romI2CWriteReg(i2cBBPLL, i2cBBPLLHostID, bbpllOCEnbFcal, 0x9a)
	romI2CWriteReg(i2cBBPLL, i2cBBPLLHostID, bbpllOCEnbVcon, 0x00)
	romI2CWriteReg(i2cBBPLL, i2cBBPLLHostID, bbpllBBADCCal70, 0x00)

	var endiv5, dsmp, div70 uint8
	if pllMHz == 480 {
		endiv5 = 0xc3
		dsmp = 0x74
		div70 = 28
	} else {
		endiv5 = 0x43
		dsmp = 0x84
		div70 = 32
	}
	// Values for 40MHz XTAL, see ESP-IDF clk_ll_bbpll_set_config.
	romI2CWriteReg(i2cBBPLL, i2cBBPLLHostID, bbpllENDIV5, endiv5)
	romI2CWriteReg(i2cBBPLL, i2cBBPLLHostID, bbpllBBADCDSMP, dsmp)
	romI2CWriteReg(i2cBBPLL, i2cBBPLLHostID, bbpllOCLRef, 0)
	romI2CWriteReg(i2cBBPLL, i2cBBPLLHostID, bbpllOCDiv70, div70)
	romI2CWriteReg(i2cBBPLL, i2cBBPLLHostID, bbpllOCDCur, (3<<6)|6) // OC_BW=3, OC_DCUR=6.
}
