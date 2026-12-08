//go:build esp32c5

package runtime

import (
	"device/esp"
	"machine"
	"runtime/volatile"
	"unsafe"
)

// numCPUInterrupts is SOC_CPU_INTR_NUM in ESP-IDF soc/esp32c5/include/soc/soc_caps.h.
const numCPUInterrupts = 32

// TIMG0 runs from the 48MHz XTAL. Divider 6 gives 8MHz ticks, 125ns each.
const (
	timerDivider = 6
	nsPerTick    = 125
	timerConfig  = esp.TIMG_T_CONFIG_EN | esp.TIMG_T_CONFIG_INCREASE | timerDivider<<esp.TIMG_T_CONFIG_DIVIDER_Pos
)

// This is the function called on startup after the flash (IROM/DROM) is
// initialized and the stack pointer has been set.
//
//export main
func main() {
	// Disable the watchdog timers.
	esp.TIMG0.WDTWPROTECT.Set(0x50D83AA1)
	esp.TIMG0.WDTCONFIG0.Set(0)
	esp.TIMG1.WDTWPROTECT.Set(0x50D83AA1)
	esp.TIMG1.WDTCONFIG0.Set(0)
	esp.LP_WDT.WDTWPROTECT.Set(0x50D83AA1)
	esp.LP_WDT.WDTCONFIG0.Set(0)
	esp.LP_WDT.SWD_WPROTECT.Set(0x50D83AA1)
	esp.LP_WDT.SWD_CONF.SetBits(esp.LP_WDT_SWD_CONF_SWD_DISABLE)

	initAPM()

	// After a power on the ROM leaves the CPU on XTAL and the BBPLL is not set up.
	// Run from XTAL, calibrate the BBPLL at 480MHz, then switch to 240MHz.
	// See rtc_clk_cpu_freq_set_config in ESP-IDF esp_hw_support/port/esp32c5/rtc_clk.c.
	setCPUClock(0, 0, 0)
	initBBPLL()
	setCPUClock(3, 0, 5)

	// Select XTAL as the TIMG0 clock. See ESP-IDF hal/esp32c5/include/hal/timer_ll.h.
	esp.PCR.TIMERGROUP[0].SetCONF_CLK_EN(1)
	esp.PCR.TIMERGROUP[0].SetTIMER_CLK_CONF_TIMER_CLK_SEL(0)
	esp.PCR.TIMERGROUP[0].SetTIMER_CLK_CONF_TIMER_CLK_EN(1)

	clearbss()

	interruptInit()

	// Initialize main system timer used for time.Now.
	initTimer()

	// Initialize timer alarm interrupt for the scheduler.
	initTimerInterrupt()

	// Initialize the heap, call main.main, etc.
	run()

	// Fallback: if main ever returns, hang the CPU.
	exit(0)
}

func init() {
	initStdio()
}

// initAPM lets DMA and the other bus masters reach memory. After reset the APM
// blocks all masters but the HP CPU. See bootloader_init_mem in ESP-IDF bootloader_support/src/bootloader_mem.c.
func initAPM() {
	// FUNC_CTRL of HP_APM, LP_APM0, LP_APM and CPU_APM, from ESP-IDF soc/esp32c5/register/soc/*apm_reg.h.
	for _, addr := range [...]uintptr{0x600990c4, 0x600998c4, 0x600b38c4, 0x6009a0c4} {
		(*volatile.Register32)(unsafe.Pointer(addr)).Set(0)
	}
	// Put every master in APM_MASTER_MASK_ALL in TEE mode, see soc/esp32c5/include/soc/apm_defs.h.
	const masters = 0x03ce017f
	for id := uintptr(0); id < 32; id++ {
		if masters>>id&1 != 0 {
			(*volatile.Register32)(unsafe.Pointer(0x60098000 + id*4)).Set(0)
		}
	}
	esp.LP_TEE.M0_MODE_CTRL.Set(0)
}

// setCPUClock selects the CPU clock source and the CPU and AHB dividers.
// AHB must stay at or below 48MHz, see ESP-IDF hal/esp32c5/include/hal/clk_tree_ll.h.
func setCPUClock(src, cpuDiv, ahbDiv uint32) {
	esp.PCR.SetCPU_FREQ_CONF_CPU_DIV_NUM(cpuDiv)
	esp.PCR.SetAHB_FREQ_CONF_AHB_DIV_NUM(ahbDiv)
	esp.PCR.SetSYSCLK_CONF_SOC_CLK_SEL(src)
	esp.PCR.SetBUS_CLK_UPDATE_BUS_CLOCK_UPDATE(1)
	for esp.PCR.GetBUS_CLK_UPDATE_BUS_CLOCK_UPDATE() != 0 {
	}
}

// BBPLL calibration bits in I2C_ANA_MST ANA_CONF0.
// See ESP-IDF soc/esp32c5/include/soc/regi2c_defs.h.
const (
	bbpllStopForceHigh = 1 << 2
	bbpllStopForceLow  = 1 << 3
	bbpllCalDone       = 1 << 24
)

// initBBPLL powers on the BBPLL and calibrates it for 480MHz from the 48MHz XTAL.
// See clk_ll_bbpll_enable and clk_ll_bbpll_set_config in ESP-IDF hal/esp32c5/include/hal/clk_tree_ll.h.
func initBBPLL() {
	// Ungate the analog I2C master clocks. See ESP-IDF esp_hw_support/port/esp32c5/rtc_clk_init.c
	// rtc_clk_modem_clock_domain_active_state_icg_map_preinit and bootloader_esp32c5.c bootloader_hardware_init.
	const active = 1 << 2
	esp.PMU.SetHP_ACTIVE_ICG_MODEM_HP_ACTIVE_DIG_ICG_MODEM_CODE(2)
	esp.MODEM_SYSCON.SetCLK_CONF_POWER_ST_CLK_MODEM_APB_ST_MAP(esp.MODEM_SYSCON.GetCLK_CONF_POWER_ST_CLK_MODEM_APB_ST_MAP() | active)
	esp.MODEM_LPCON.SetCLK_CONF_POWER_ST_CLK_I2C_MST_ST_MAP(esp.MODEM_LPCON.GetCLK_CONF_POWER_ST_CLK_I2C_MST_ST_MAP() | active)
	esp.MODEM_LPCON.SetCLK_CONF_POWER_ST_CLK_LP_APB_ST_MAP(esp.MODEM_LPCON.GetCLK_CONF_POWER_ST_CLK_LP_APB_ST_MAP() | active)
	esp.PMU.SetIMM_MODEM_ICG_UPDATE_DIG_ICG_MODEM_EN(1)
	esp.PMU.SetIMM_SLEEP_SYSCLK_UPDATE_DIG_ICG_SWITCH(1)
	esp.MODEM_LPCON.SetCLK_CONF_CLK_I2C_MST_EN(1)
	esp.MODEM_LPCON.SetCLK_CONF_FORCE_ON_CLK_I2C_MST_FO(1)
	esp.MODEM_SYSCON.SetCLK_CONF_CLK_I2C_MST_SEL_160M(1)

	esp.PMU.SetIMM_HP_CK_POWER_TIE_HIGH_XPD_BB_I2C(1)
	esp.PMU.SetIMM_HP_CK_POWER_TIE_HIGH_XPD_BBPLL(1)
	esp.PMU.SetIMM_HP_CK_POWER_TIE_HIGH_XPD_BBPLL_I2C(1)
	esp.PMU.SetIMM_HP_CK_POWER_TIE_HIGH_GLOBAL_BBPLL_ICG(1)

	conf0 := &esp.I2C_ANA_MST.ANA_CONF0
	conf0.ClearBits(bbpllStopForceHigh)
	conf0.SetBits(bbpllStopForceLow)

	// Register values from ESP-IDF soc/esp32c5/include/soc/regi2c_bbpll.h.
	bbpllWrite(2, 7, 0, 5<<4|1) // DCHGP 5, REF_DIV 1
	bbpllWrite(3, 7, 0, 10)     // DIV_7_0
	bbpllWrite(5, 2, 0, 1)      // DR1
	bbpllWrite(5, 6, 4, 1)      // DR3
	bbpllWrite(6, 7, 6, 1)      // DLREF_SEL
	bbpllWrite(6, 5, 4, 3)      // DHREF_SEL
	bbpllWrite(9, 1, 0, 3)      // VCO_DBIAS

	for conf0.Get()&bbpllCalDone == 0 {
	}
	ets_delay_us(10)
	conf0.ClearBits(bbpllStopForceLow)
	conf0.SetBits(bbpllStopForceHigh)
}

//export ets_delay_us
func ets_delay_us(us uint32)

// bbpllWrite sets bits msb..lsb of a BBPLL register over the analog I2C master.
// See ESP-IDF esp_rom/patches/esp_rom_hp_regi2c_esp32c5.c regi2c_write_mask_impl.
func bbpllWrite(reg, msb, lsb, data uint8) {
	const (
		block  = 0x66
		mstSel = 1 << 9
		rdMask = ^uint32(1<<7) & 0xffffff
		busy   = 1 << 25
		wrCntl = 1 << 24
	)
	esp.I2C_ANA_MST.ANA_CONF1.Set(rdMask)
	ctrl := &esp.I2C_ANA_MST.I2C1_CTRL
	if esp.I2C_ANA_MST.ANA_CONF2.Get()&mstSel != 0 {
		ctrl = &esp.I2C_ANA_MST.I2C0_CTRL
	}
	for ctrl.Get()&busy != 0 {
	}
	ctrl.Set(block | uint32(reg)<<8)
	for ctrl.Get()&busy != 0 {
	}
	mask := uint32(1<<(msb-lsb+1)-1) << lsb
	val := (ctrl.Get()>>16)&0xff&^mask | uint32(data)<<lsb&mask
	ctrl.Set(block | uint32(reg)<<8 | wrCntl | val<<16)
	for ctrl.Get()&busy != 0 {
	}
}

// sleepTicks waits until the given number of ticks have elapsed, using the
// TIMG0 alarm interrupt.
func sleepTicks(d timeUnit) {
	machine.FlushSerial()
	target := ticks() + d
	for ticks() < target {
		interruptPending.Set(0)

		esp.TIMG0.T[0].ALARMLO.Set(uint32(target))
		esp.TIMG0.T[0].ALARMHI.Set(uint32(target >> 32))

		// Enable the alarm. It clears itself when the alarm fires.
		esp.TIMG0.T[0].CONFIG.SetBits(esp.TIMG_T_CONFIG_ALARM_EN)

		for interruptPending.Get() == 0 {
			if ticks() >= target {
				return
			}
		}
	}
}

// interruptMap returns the interrupt matrix register of an interrupt source.
func interruptMap(irq int) *volatile.Register32 {
	return (*volatile.Register32)(unsafe.Add(unsafe.Pointer(&esp.INTERRUPT_CORE0.CORE_0_INTR_MAP0), irq*4))
}
