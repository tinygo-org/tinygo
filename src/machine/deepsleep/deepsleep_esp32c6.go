//go:build esp32c6

package deepsleep

import (
	"device/esp"
	"machine"
	"runtime/interrupt"
	"runtime/volatile"
	"time"
	"unsafe"
)

// RetainedCount is the number of retained registers, LP_AON STORE2 and
// STORE3. The ADC uses STORE0 and STORE1, the ROM uses STORE4 to STORE9.
const RetainedCount = 2

const (
	// ESP-IDF esp32c6 clk_tree_defs.h SOC_CLK_RC_FAST_FREQ_APPROX, rounded down.
	rcFastHz = 17_000_000

	// ESP-IDF esp32c6 pmu_bit_defs.h.
	pmuExt1WakeupEn    = 1 << 1
	pmuLPTimerWakeupEn = 1 << 4

	lpPinCount = 8

	// ESP-IDF esp32c6 regi2c_dig_reg.h.
	i2cDigReg  = 0x6D
	i2cAnaBase = 0x600AF800
)

var (
	sleepTime time.Duration
	wakeMask  uint32
	wakeLevel uint32

	retained = [RetainedCount]*volatile.Register32{&esp.LP_AON.STORE2, &esp.LP_AON.STORE3}
)

func init() {
	// Give pads held by an earlier sleep back to the digital GPIO matrix.
	held := esp.LP_AON.GPIO_HOLD0.Get() & (1<<lpPinCount - 1)
	esp.LP_AON.GPIO_MUX.ClearBits(held)
	esp.LP_AON.GPIO_HOLD0.ClearBits(held)
}

// WakeAfter sets the timer to wake the chip d after Sleep is called. Zero
// turns the timer off.
func WakeAfter(d time.Duration) error {
	if d < 0 {
		return ErrDuration
	}
	sleepTime = d
	return nil
}

// WakeOnPin wakes the chip when pin is at level. GPIO0 to GPIO7 can wake the
// chip, each with its own level.
func WakeOnPin(pin machine.Pin, level bool) error {
	if pin >= lpPinCount {
		return ErrPin
	}
	bit := uint32(1) << pin
	wakeMask |= bit
	if level {
		wakeLevel |= bit
	} else {
		wakeLevel &^= bit
	}

	// ESP-IDF sleep_modes.c ext1_wakeup_prepare and esp32c6 rtc_io_ll.h.
	esp.LP_PERI.SetCLK_EN_LP_IO_CK_EN(1)
	esp.LP_AON.GPIO_MUX.SetBits(bit)
	pad := lpPad(pin)
	cfg := pad.Get() &^ (esp.LP_IO_GPIO_MCU_SEL_Msk | esp.LP_IO_GPIO_FUN_WPU | esp.LP_IO_GPIO_FUN_WPD)
	cfg |= esp.LP_IO_GPIO_FUN_IE
	if level {
		cfg |= esp.LP_IO_GPIO_FUN_WPD
	} else {
		cfg |= esp.LP_IO_GPIO_FUN_WPU
	}
	pad.Set(cfg)
	return nil
}

// Sleep powers the chip down until a wake source fires. The wake is a reset.
// Sleep does not return, if the chip rejects the sleep it resets.
func Sleep() error {
	var wake uint32
	if wakeMask != 0 {
		a := esp.LP_AON
		a.GPIO_HOLD0.SetBits(wakeMask)
		a.EXT_WAKEUP_CNTL.SetBits(esp.LP_AON_EXT_WAKEUP_CNTL_EXT_WAKEUP_STATUS_CLR)
		a.EXT_WAKEUP_CNTL.Set(a.EXT_WAKEUP_CNTL.Get()&^(esp.LP_AON_EXT_WAKEUP_CNTL_EXT_WAKEUP_SEL_Msk|esp.LP_AON_EXT_WAKEUP_CNTL_EXT_WAKEUP_LV_Msk) |
			wakeMask<<esp.LP_AON_EXT_WAKEUP_CNTL_EXT_WAKEUP_SEL_Pos | wakeLevel<<esp.LP_AON_EXT_WAKEUP_CNTL_EXT_WAKEUP_LV_Pos)
		wake |= pmuExt1WakeupEn
	}

	slowHz := slowClockHz()
	if sleepTime > 0 {
		// ESP-IDF lp_timer_hal.c lp_timer_hal_set_alarm_target.
		target := lpTicks() + durationTicks(sleepTime, slowHz)
		t := esp.LP_TIMER
		t.INT_CLR.Set(esp.LP_TIMER_INT_CLR_SOC_WAKEUP)
		t.TAR0_LOW.Set(uint32(target))
		t.TAR0_HIGH.Set(uint32(target>>32)&0xFFFF | esp.LP_TIMER_TAR0_HIGH_MAIN_TIMER_TAR_EN0)
		wake |= pmuLPTimerWakeupEn
	}

	pmuInit()
	pmuSleepInit(slowHz, wakeMask != 0)

	// Drop the USB pull-ups so the host enumerates the board again after the wake.
	esp.USB_DEVICE.CONF0.Set(esp.USB_DEVICE.CONF0.Get()&^(esp.USB_DEVICE_CONF0_DP_PULLUP|esp.USB_DEVICE_CONF0_DM_PULLUP) |
		esp.USB_DEVICE_CONF0_PAD_PULL_OVERRIDE)

	interrupt.Disable()
	// Run the CPU from the crystal so the PLL can power down.
	esp.PCR.SYSCLK_CONF.ClearBits(esp.PCR_SYSCLK_CONF_SOC_CLK_SEL_Msk | esp.PCR_SYSCLK_CONF_LS_DIV_NUM_Msk)

	// ESP-IDF esp32c6 pmu_sleep.c pmu_sleep_start.
	p := esp.PMU
	esp.LP_AON.STORE9.SetBits(1)
	p.SLP_WAKEUP_CNTL2.Set(wake)
	p.SLP_WAKEUP_CNTL1.Set(esp.PMU_SLP_WAKEUP_CNTL1_SLP_REJECT_EN)
	p.INT_CLR.Set(esp.PMU_INT_CLR_SOC_WAKEUP | esp.PMU_INT_CLR_SOC_SLEEP_REJECT)
	p.SLP_WAKEUP_CNTL4.Set(esp.PMU_SLP_WAKEUP_CNTL4_SLP_REJECT_CAUSE_CLR)
	p.SLP_WAKEUP_CNTL0.Set(esp.PMU_SLP_WAKEUP_CNTL0_SLEEP_REQ)
	for !p.INT_RAW.HasBits(esp.PMU_INT_RAW_SOC_WAKEUP | esp.PMU_INT_RAW_SOC_SLEEP_REJECT) {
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

// pmuInit sets the parts of ESP-IDF esp32c6 pmu_init.c that deep sleep needs.
// TinyGo has no second stage bootloader to do it.
func pmuInit() {
	// The PMU runs from the LP fast clock, which must not be the crystal it powers
	// down. ESP-IDF esp32c6 rtc_clk_init.c and clk.c esp_perip_clk_init.
	esp.LP_CLKRST.SetLP_CLK_CONF_FAST_CLK_SEL(0)
	esp.LP_CLKRST.LP_CLK_PO_EN.Set(0)

	p := esp.PMU
	p.RF_PWC.SetBits(esp.PMU_RF_PWC_PERIF_I2C_RSTB | esp.PMU_RF_PWC_XPD_PERIF_I2C)

	// Let the PMU drive the regulators, ESP-IDF regi2c_dig_reg.h.
	esp.MODEM_LPCON.SetCLK_CONF_CLK_I2C_MST_EN(1)
	regi2cWriteMask(i2cDigReg, 5, 7, 7, 1)
	regi2cWriteMask(i2cDigReg, 7, 7, 7, 1)
	regi2cWriteMask(i2cDigReg, 13, 2, 2, 0)
	regi2cWriteMask(i2cDigReg, 13, 3, 3, 0)

	// The PMU applies the HP_ACTIVE settings on wake. Keep the PLL powered so
	// the runtime can switch to it, ESP-IDF esp32c6 pmu_param.c.
	p.HP_ACTIVE_HP_CK_POWER.SetBits(esp.PMU_HP_ACTIVE_HP_CK_POWER_HP_ACTIVE_XPD_BB_I2C | esp.PMU_HP_ACTIVE_HP_CK_POWER_HP_ACTIVE_XPD_BBPLL_I2C |
		esp.PMU_HP_ACTIVE_HP_CK_POWER_HP_ACTIVE_XPD_BBPLL)
	p.HP_ACTIVE_SYSCLK.SetBits(esp.PMU_HP_ACTIVE_SYSCLK_HP_ACTIVE_ICG_SYS_CLOCK_EN)
	p.HP_ACTIVE_BIAS.SetBits(esp.PMU_HP_ACTIVE_BIAS_HP_ACTIVE_XPD_BIAS)

	// HP_SLEEP clock and system defaults, ESP-IDF esp32c6 pmu_param.c.
	p.HP_SLEEP_ICG_HP_FUNC.Set(0)
	p.HP_SLEEP_ICG_HP_APB.Set(0)
	p.HP_SLEEP_ICG_MODEM.Set(0)
	p.HP_SLEEP_SYSCLK.Set(p.HP_SLEEP_SYSCLK.Get()&^0xFC00_0000 |
		esp.PMU_HP_SLEEP_SYSCLK_HP_SLEEP_SYS_CLK_SLP_SEL | esp.PMU_HP_SLEEP_SYSCLK_HP_SLEEP_ICG_SLP_SEL)
	p.HP_SLEEP_HP_SYS_CNTL.Set(p.HP_SLEEP_HP_SYS_CNTL.Get()&^0x3F00_0000 |
		esp.PMU_HP_SLEEP_HP_SYS_CNTL_HP_SLEEP_UART_WAKEUP_EN | esp.PMU_HP_SLEEP_HP_SYS_CNTL_HP_SLEEP_DIG_PAD_SLP_SEL |
		esp.PMU_HP_SLEEP_HP_SYS_CNTL_HP_SLEEP_DIG_PAUSE_WDT | esp.PMU_HP_SLEEP_HP_SYS_CNTL_HP_SLEEP_DIG_CPU_STALL)
	p.HP_SLEEP_HP_REGULATOR0.Set(p.HP_SLEEP_HP_REGULATOR0.Get() &^ 0xFFFF_0000)
	p.HP_SLEEP_HP_REGULATOR1.Set(p.HP_SLEEP_HP_REGULATOR1.Get() &^ 0xFFFF_FF00)
	p.IMM_MODEM_ICG.Set(esp.PMU_IMM_MODEM_ICG_UPDATE_DIG_ICG_MODEM_EN)
	p.IMM_SLEEP_SYSCLK.Set(esp.PMU_IMM_SLEEP_SYSCLK_UPDATE_DIG_ICG_SWITCH)
	p.SLP_WAKEUP_CNTL3.Set(p.SLP_WAKEUP_CNTL3.Get()&^esp.PMU_SLP_WAKEUP_CNTL3_SLEEP_PRT_SEL_Msk |
		2<<esp.PMU_SLP_WAKEUP_CNTL3_SLEEP_PRT_SEL_Pos)

	// Clear the force bits, pmu_init.c pmu_power_domain_force_default.
	const force = 0x3F
	p.POWER_PD_TOP_CNTL.ClearBits(force)
	p.POWER_PD_HPAON_CNTL.ClearBits(force)
	p.POWER_PD_HPCPU_CNTL.ClearBits(force)
	p.POWER_PD_HPWIFI_CNTL.ClearBits(force)
	p.POWER_PD_LPPERI_CNTL.ClearBits(force)
	p.POWER_PD_MEM_CNTL.ClearBits(esp.PMU_POWER_PD_MEM_CNTL_FORCE_HP_MEM_NO_ISO_Msk)
}

// pmuSleepInit is ESP-IDF esp32c6 pmu_sleep.c pmu_sleep_init for deep sleep
// with the pmu_param.h defaults. keepLP keeps the LP peripherals on for pin wake.
func pmuSleepInit(slowHz uint64, keepLP bool) {
	p := esp.PMU

	// Power, PMU_SLEEP_POWER_CONFIG_DEFAULT.
	p.HP_SLEEP_DIG_POWER.Set(esp.PMU_HP_SLEEP_DIG_POWER_HP_SLEEP_VDD_SPI_PD_EN | esp.PMU_HP_SLEEP_DIG_POWER_HP_SLEEP_PD_HP_WIFI_PD_EN |
		esp.PMU_HP_SLEEP_DIG_POWER_HP_SLEEP_PD_HP_CPU_PD_EN | esp.PMU_HP_SLEEP_DIG_POWER_HP_SLEEP_PD_HP_AON_PD_EN |
		esp.PMU_HP_SLEEP_DIG_POWER_HP_SLEEP_PD_TOP_PD_EN)
	p.HP_SLEEP_HP_CK_POWER.Set(esp.PMU_HP_SLEEP_HP_CK_POWER_HP_SLEEP_I2C_ISO_EN | esp.PMU_HP_SLEEP_HP_CK_POWER_HP_SLEEP_I2C_RETENTION)
	p.HP_SLEEP_XTAL.Set(0)
	p.HP_SLEEP_LP_DIG_POWER.Set(0)
	p.HP_SLEEP_LP_CK_POWER.Set(esp.PMU_HP_SLEEP_LP_CK_POWER_HP_SLEEP_XPD_FOSC_CLK)
	if keepLP {
		p.LP_SLEEP_LP_DIG_POWER.Set(0)
	} else {
		p.LP_SLEEP_LP_DIG_POWER.Set(esp.PMU_LP_SLEEP_LP_DIG_POWER_LP_SLEEP_PD_LP_PERI_PD_EN)
	}
	p.LP_SLEEP_LP_CK_POWER.Set(0)
	p.LP_SLEEP_XTAL.Set(0)

	// Analog, PMU_SLEEP_ANALOG_DSLP_CONFIG_DEFAULT.
	p.HP_SLEEP_BIAS.Set(p.HP_SLEEP_BIAS.Get()&^0xFE00_0000 | esp.PMU_HP_SLEEP_BIAS_HP_SLEEP_PD_CUR | esp.PMU_HP_SLEEP_BIAS_SLEEP)
	p.LP_SLEEP_BIAS.Set(p.LP_SLEEP_BIAS.Get()&^0xFE00_0000 | esp.PMU_LP_SLEEP_BIAS_LP_SLEEP_PD_CUR | esp.PMU_LP_SLEEP_BIAS_SLEEP |
		12<<esp.PMU_LP_SLEEP_BIAS_LP_SLEEP_DBG_ATTEN_Pos)
	p.LP_SLEEP_LP_REGULATOR0.Set(p.LP_SLEEP_LP_REGULATOR0.Get()&^0xFFE0_0000 | esp.PMU_LP_SLEEP_LP_REGULATOR0_LP_SLEEP_LP_REGULATOR_XPD |
		23<<esp.PMU_LP_SLEEP_LP_REGULATOR0_LP_SLEEP_LP_REGULATOR_DBIAS_Pos)
	p.LP_SLEEP_LP_REGULATOR1.Set(p.LP_SLEEP_LP_REGULATOR1.Get() &^ esp.PMU_LP_SLEEP_LP_REGULATOR1_LP_SLEEP_LP_REGULATOR_DRV_B_Msk)

	// Wait times from ESP-IDF esp32c6 pmu_param.h PMU_SLEEP_MC_DEFAULT,
	// converted as pmu_sleep.c pmu_sleep_param_config_default does.
	slow := func(us uint64) uint32 { return uint32(us * slowHz / 1_000_000) }
	fast := func(us uint32) uint32 { return us * (rcFastHz / 1_000_000) }
	p.SLP_WAKEUP_CNTL3.Set(p.SLP_WAKEUP_CNTL3.Get()&^0xFFFF | slow(450)<<esp.PMU_SLP_WAKEUP_CNTL3_HP_MIN_SLP_VAL_Pos | slow(450))
	p.SLP_WAKEUP_CNTL7.Set(p.SLP_WAKEUP_CNTL7.Get()&^esp.PMU_SLP_WAKEUP_CNTL7_ANA_WAIT_TARGET_Msk | fast(154)<<esp.PMU_SLP_WAKEUP_CNTL7_ANA_WAIT_TARGET_Pos)
	p.SLP_WAKEUP_CNTL5.Set(p.SLP_WAKEUP_CNTL5.Get()&^esp.PMU_SLP_WAKEUP_CNTL5_LP_ANA_WAIT_TARGET_Msk | slow(500)<<esp.PMU_SLP_WAKEUP_CNTL5_LP_ANA_WAIT_TARGET_Pos)
	const waitMask = 0x3FFFF << esp.PMU_POWER_WAIT_TIMER0_DG_HP_POWERUP_TIMER_Pos
	p.POWER_WAIT_TIMER0.Set(p.POWER_WAIT_TIMER0.Get()&^waitMask | fast(2)<<esp.PMU_POWER_WAIT_TIMER0_DG_HP_WAIT_TIMER_Pos |
		fast(2)<<esp.PMU_POWER_WAIT_TIMER0_DG_HP_POWERUP_TIMER_Pos)
	p.POWER_WAIT_TIMER1.Set(p.POWER_WAIT_TIMER1.Get()&^(0xFFFF<<esp.PMU_POWER_WAIT_TIMER1_DG_LP_POWERUP_TIMER_Pos) | fast(2)<<esp.PMU_POWER_WAIT_TIMER1_DG_LP_WAIT_TIMER_Pos |
		fast(2)<<esp.PMU_POWER_WAIT_TIMER1_DG_LP_POWERUP_TIMER_Pos)
	// The crystal is off in sleep, so its wait counts fast clock cycles.
	p.POWER_CK_WAIT_CNTL.Set(fast(250)<<esp.PMU_POWER_CK_WAIT_CNTL_WAIT_XTL_STABLE_Pos | fast(50)<<esp.PMU_POWER_CK_WAIT_CNTL_WAIT_PLL_STABLE_Pos)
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

// lpTicks reads the LP timer, ESP-IDF lp_timer_hal.c lp_timer_hal_get_cycle_count.
func lpTicks() uint64 {
	t := esp.LP_TIMER
	t.UPDATE.Set(esp.LP_TIMER_UPDATE_MAIN_TIMER_UPDATE)
	return uint64(t.MAIN_BUF0_HIGH.Get()&0xFFFF)<<32 | uint64(t.MAIN_BUF0_LOW.Get())
}

// lpPad returns the LP_IO GPIOn register of an LP pin.
func lpPad(pin machine.Pin) *volatile.Register32 {
	return (*volatile.Register32)(unsafe.Add(unsafe.Pointer(&esp.LP_IO.GPIO0), uintptr(pin)*4))
}

func timerGroupClockEnable() {
	esp.PCR.TIMERGROUP[0].SetCONF_CLK_EN(1)
}
