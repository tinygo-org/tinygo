//go:build py32f403xx && py32f403_hse12_72mhz

package runtime

import (
	"device/arm"
	"device/py32"
	"runtime/volatile"
	_ "unsafe"
)

//go:linkname setCPUFrequency machine.setCPUFrequency
func setCPUFrequency(frequency uint32)

// PY32F403 RM p26 and RCC pp75-90 define flash latency and clock selection.
// Puya RCC_HSE_8_16MHz selects HSEDRV=2 for the 12MHz crystal.
func configureHSI() {
	// Start from HSI even if a bootloader left another clock selected.
	py32.RCC.CR.SetBits(py32.RCC_CR_HSION)
	if !py32WaitClock(&py32.RCC.CR, py32.RCC_CR_HSIRDY, py32.RCC_CR_HSIRDY) {
		panic("PY32F403: HSI not ready")
	}
	py32.RCC.SetCFGR_SW(0)
	if !py32WaitClock(&py32.RCC.CFGR, py32.RCC_CFGR_SWS_Msk, 0) {
		panic("PY32F403: cannot select HSI")
	}

	py32.RCC.CR.ClearBits(py32.RCC_CR_PLLON | py32.RCC_CR_HSEON)
	if !py32WaitClock(&py32.RCC.CR, py32.RCC_CR_PLLRDY|py32.RCC_CR_HSERDY, 0) {
		panic("PY32F403: oscillators did not stop")
	}
	py32.RCC.CR.ClearBits(py32.RCC_CR_HSEBYP)
	py32.RCC.SetCFGR2_HSEDRV(2)

	// 72MHz requires THREE wait states, not the STM32 72MHz encoding.
	py32.FLASH.ACR.SetBits(py32.FLASH_ACR_PRFTEN)
	py32.FLASH.SetACR_LATENCY(3)
	if !py32WaitClock(&py32.FLASH.ACR, py32.FLASH_ACR_LATENCY_Msk, 3) {
		panic("PY32F403: flash latency not set")
	}

	// HCLK, APB1 and APB2 = 72MHz. PLL input = HSE / 1.
	// PLLMULL=4 encodes x6; USBPRE=0 encodes PLL / 1.5 = 48MHz.
	cfgr := py32.RCC.CFGR.Get()
	cfgr &^= py32.RCC_CFGR_HPRE_Msk | py32.RCC_CFGR_PPRE1_Msk |
		py32.RCC_CFGR_PPRE2_Msk | py32.RCC_CFGR_PLLSRC_Msk |
		py32.RCC_CFGR_PLLXTPRE_Msk | py32.RCC_CFGR_PLLMULL_L_Msk |
		py32.RCC_CFGR_PLLMULL_H_Msk | py32.RCC_CFGR_USBPRE_L_Msk |
		py32.RCC_CFGR_USBPRE_H_Msk | py32.RCC_CFGR_SW_Msk
	cfgr |= py32.RCC_CFGR_PLLSRC | 4<<py32.RCC_CFGR_PLLMULL_L_Pos
	py32.RCC.CFGR.Set(cfgr)
	py32.RCC.CFGR1.ClearBits(py32.RCC_CFGR1_USBSELHSI48)

	py32.RCC.CR.SetBits(py32.RCC_CR_HSEON)
	if !py32WaitClock(&py32.RCC.CR, py32.RCC_CR_HSERDY, py32.RCC_CR_HSERDY) {
		panic("PY32F403: 12MHz HSE not ready")
	}
	py32.RCC.CR.SetBits(py32.RCC_CR_PLLON)
	if !py32WaitClock(&py32.RCC.CR, py32.RCC_CR_PLLRDY, py32.RCC_CR_PLLRDY) {
		panic("PY32F403: PLL not ready")
	}
	py32.RCC.SetCFGR_SW(2)
	if !py32WaitClock(&py32.RCC.CFGR, py32.RCC_CFGR_SWS_Msk, 2<<py32.RCC_CFGR_SWS_Pos) {
		panic("PY32F403: cannot select PLL")
	}
	arm.Asm("dsb\nisb")
	setCPUFrequency(72_000_000)
}

// Startup has no timer yet. Bound every readiness poll and fail explicitly.
func py32WaitClock(reg *volatile.Register32, mask, value uint32) bool {
	for retries := uint32(1_000_000); retries != 0; retries-- {
		if reg.Get()&mask == value {
			return true
		}
	}
	return false
}
