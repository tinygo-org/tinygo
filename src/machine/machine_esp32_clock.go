//go:build esp32

package machine

import (
	"device/esp"
	"errors"
	"runtime/interrupt"
)

// CPU frequencies supported by the ESP32 clock tree with the APB clock at 80MHz.
// These match the values used by ESP-IDF.
const (
	CPUFreq80MHz  uint32 = 80_000_000
	CPUFreq160MHz uint32 = 160_000_000
	CPUFreq240MHz uint32 = 240_000_000
)

const (
	xtalFreqMHz = 40 // ESP32 modules use a 40MHz crystal.
	pll320MHz   = 320
	pll480MHz   = 480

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

var errUnsupportedCPUFrequency = errors.New("machine: unsupported CPU frequency, supported: 80, 160, 240 MHz")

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

// GetCPUFrequency returns the current CPU frequency.
func GetCPUFrequency() (uint32, error) {
	if esp.RTC_CNTL.GetCLK_CONF_SOC_CLK_SEL() != esp.RTC_CNTL_CLK_CONF_SOC_CLK_SEL_PLL {
		return 0, errors.New("machine: CPU clock is not running from PLL")
	}
	switch esp.DPORT.GetCPU_PER_CONF_CPUPERIOD_SEL() {
	case 0:
		return CPUFreq80MHz, nil
	case 1:
		return CPUFreq160MHz, nil
	case 2:
		return CPUFreq240MHz, nil
	}
	return 0, errors.New("machine: invalid CPU frequency in CPU_PER_CONF")
}

// SetCPUFrequency selects one of the PLL-based CPU frequencies. The APB clock
// remains at 80MHz. 240MHz requires a 480MHz BBPLL and a higher digital bias.
func SetCPUFrequency(frequency uint32) error {
	var mhz, cpuSel, pllMHz uint32
	switch frequency {
	case CPUFreq80MHz:
		mhz, cpuSel, pllMHz = 80, 0, pll320MHz
	case CPUFreq160MHz:
		mhz, cpuSel, pllMHz = 160, 1, pll320MHz
	case CPUFreq240MHz:
		mhz, cpuSel, pllMHz = 240, 2, pll480MHz
	default:
		return errUnsupportedCPUFrequency
	}

	current, err := GetCPUFrequency()
	if err != nil {
		return err
	}
	if current == frequency {
		return nil
	}

	currentPLL := uint32(pll320MHz)
	if current == CPUFreq240MHz {
		currentPLL = pll480MHz
	}

	mask := interrupt.Disable()
	if currentPLL == pllMHz {
		// PLL is already running at the target frequency.
		cpuToPLL(mhz, cpuSel)
		interrupt.Restore(mask)
		return nil
	}
	// Keep BBPLL powered while changing its frequency. Powering BBPLL down
	// breaks the WiFi data path after the clock switch.
	cpuToXTAL()
	esp.RTC_CNTL.SetREG_DIG_DBIAS_WAK(dbiasHighPerf())
	romDelayUs(3)
	bbpllConfigure(pllMHz)
	romDelayUs(160)
	cpuToPLL(mhz, cpuSel)
	interrupt.Restore(mask)
	return nil
}

//go:section .iram
func cpuToXTAL() {
	setTicksPerUs(xtalFreqMHz)
	esp.APB_CTRL.SetSYSCLK_CONF_PRE_DIV_CNT(0)
	esp.APB_CTRL.XTAL_TICK_CONF.Set(xtalFreqMHz - 1)
	esp.RTC_CNTL.SetCLK_CONF_SOC_CLK_SEL(0)
	romDelayUs(5)
	esp.RTC_CNTL.SetREG_DIG_DBIAS_WAK(dbias1V10)
}

//go:section .iram
func cpuToPLL(mhz, cpuSel uint32) {
	esp.RTC_CNTL.SetREG_DIG_DBIAS_WAK(dbiasHighPerf())
	romDelayUs(3)
	esp.DPORT.SetCPU_PER_CONF_CPUPERIOD_SEL(cpuSel)
	esp.APB_CTRL.PLL_TICK_CONF.Set(79) // APB 80MHz divided by 80 gives 1MHz REF_TICK.
	esp.RTC_CNTL.SetCLK_CONF_SOC_CLK_SEL(esp.RTC_CNTL_CLK_CONF_SOC_CLK_SEL_PLL)
	setTicksPerUs(mhz)
	romDelayUs(30)
}

//go:section .iram
func bbpllConfigure(pllMHz uint32) {
	// BBPLL reset values, see ESP-IDF clk_ll_bbpll_enable.
	romI2CWriteReg(i2cBBPLL, i2cBBPLLHostID, bbpllIRCalDelay, 0x18)
	romI2CWriteReg(i2cBBPLL, i2cBBPLLHostID, bbpllIRCalExtCap, 0x20)
	romI2CWriteReg(i2cBBPLL, i2cBBPLLHostID, bbpllOCEnbFcal, 0x9a)
	romI2CWriteReg(i2cBBPLL, i2cBBPLLHostID, bbpllOCEnbVcon, 0x00)
	romI2CWriteReg(i2cBBPLL, i2cBBPLLHostID, bbpllBBADCCal70, 0x00)

	var endiv5, dsmp, div70 uint8
	if pllMHz == pll480MHz {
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
