//go:build esp32

package deepsleep

import (
	"device/esp"
	"machine"
	"runtime/interrupt"
	"runtime/volatile"
	"time"
)

const (
	// Wakeup sources, ESP32 TRM v5.9 Table 9.3-2.
	rtcExt1TrigEn  = 1 << 1
	rtcTimerTrigEn = 1 << 3

	// Deep sleep voltages of ESP-IDF f4af9832 esp32 rtc_sleep.c:106-111 with
	// rtc_cntl_reg.h:1125, 1055.
	rtcDbias0V90    = 0
	dbgAttenDefault = 3

	// The crystal depends on the module, TinyGo has no setting for it. The chip also takes
	// 26 MHz (ESP32 TRM v5.9 section 9.3.9), then the sleep is 40/26 times too long.
	xtalHz = 40_000_000
	// ESP-IDF esp32 Kconfig.rtc RTC_CLK_CAL_CYCLES and ESP32 TRM v5.9 section 9.3.7.
	slowCalCycles = 1024
	rcSlowHz      = 150_000
	// TIMGn_RTC_CALI_CLK_SEL, ESP32 TRM v5.9 Register 10.18.
	calRCSlow = 0

	// ESP-IDF default trim of the RC clocks, f4af9832 esp32 rtc_clk_init.c:60-64, rtc.h:117-119,
	// rtc_cntl_reg.h:1101, 900. RC_FAST divider 1, ESP32 TRM v5.9 Register 9.24.
	rcSlowDcap         = 255
	rcFastDfreq        = 172
	rcFastDivSel       = 0
	rcFastEnableWait   = 5
	rcFastEnableDelay  = 50 * time.Microsecond
	rtcFastSwitchDelay = 3 * time.Microsecond
	// ESP-IDF f4af9832 esp32 rtc_timer_ll.h:55-57 waits 1000 times 1 us for TIME_VALID.
	rtcValidTimeout = time.Millisecond

	// Deep sleep state machine times in RTC_SLOW_CLK cycles, ESP-IDF f4af9832 esp32
	// rtc_sleep.c:137-153, 269-271, rtc.h:551-555 and rtc_cntl_reg.h:309, 316.
	minSlpVal   = 128
	blockCycles = 1
	bufWait     = 20
)

// rtcPad is one RTC GPIO with its pad register bits, HOLD_FORCE bit and pull after reset.
type rtcPad struct {
	pin                          machine.Pin
	reg                          *volatile.Register32
	mux, fun, ie, rue, rde, hold uint32
	holdForce, resetPull         uint32
}

// rtcPads in the RTC GPIO order of EXT_WAKEUP1_SEL, ESP32 TRM v5.9 Table 6.11-1, Registers
// 6.47 to 6.53 and 9.36. Pads from ESP-IDF esp32 rtc_io_periph.c, pulls from Table 6.10-1.
var rtcPads = [...]rtcPad{
	{machine.GPIO36, &esp.RTC_IO.SENSOR_PADS, esp.RTC_GPIO_SENSOR_PADS_SENSE1_MUX_SEL,
		esp.RTC_GPIO_SENSOR_PADS_SENSE1_FUN_SEL_Msk, esp.RTC_GPIO_SENSOR_PADS_SENSE1_FUN_IE, 0, 0,
		esp.RTC_GPIO_SENSOR_PADS_SENSE1_HOLD, esp.RTC_CNTL_HOLD_FORCE_SENSE1, 0},
	{machine.GPIO37, &esp.RTC_IO.SENSOR_PADS, esp.RTC_GPIO_SENSOR_PADS_SENSE2_MUX_SEL,
		esp.RTC_GPIO_SENSOR_PADS_SENSE2_FUN_SEL_Msk, esp.RTC_GPIO_SENSOR_PADS_SENSE2_FUN_IE, 0, 0,
		esp.RTC_GPIO_SENSOR_PADS_SENSE2_HOLD, esp.RTC_CNTL_HOLD_FORCE_SENSE2, 0},
	{machine.GPIO38, &esp.RTC_IO.SENSOR_PADS, esp.RTC_GPIO_SENSOR_PADS_SENSE3_MUX_SEL,
		esp.RTC_GPIO_SENSOR_PADS_SENSE3_FUN_SEL_Msk, esp.RTC_GPIO_SENSOR_PADS_SENSE3_FUN_IE, 0, 0,
		esp.RTC_GPIO_SENSOR_PADS_SENSE3_HOLD, esp.RTC_CNTL_HOLD_FORCE_SENSE3, 0},
	{machine.GPIO39, &esp.RTC_IO.SENSOR_PADS, esp.RTC_GPIO_SENSOR_PADS_SENSE4_MUX_SEL,
		esp.RTC_GPIO_SENSOR_PADS_SENSE4_FUN_SEL_Msk, esp.RTC_GPIO_SENSOR_PADS_SENSE4_FUN_IE, 0, 0,
		esp.RTC_GPIO_SENSOR_PADS_SENSE4_HOLD, esp.RTC_CNTL_HOLD_FORCE_SENSE4, 0},
	{machine.GPIO34, &esp.RTC_IO.ADC_PAD, esp.RTC_GPIO_ADC_PAD_ADC1_MUX_SEL,
		esp.RTC_GPIO_ADC_PAD_ADC1_FUN_SEL_Msk, esp.RTC_GPIO_ADC_PAD_ADC1_FUN_IE, 0, 0,
		esp.RTC_GPIO_ADC_PAD_ADC1_HOLD, esp.RTC_CNTL_HOLD_FORCE_ADC1, 0},
	{machine.GPIO35, &esp.RTC_IO.ADC_PAD, esp.RTC_GPIO_ADC_PAD_ADC2_MUX_SEL,
		esp.RTC_GPIO_ADC_PAD_ADC2_FUN_SEL_Msk, esp.RTC_GPIO_ADC_PAD_ADC2_FUN_IE, 0, 0,
		esp.RTC_GPIO_ADC_PAD_ADC2_HOLD, esp.RTC_CNTL_HOLD_FORCE_ADC2, 0},
	{machine.GPIO25, &esp.RTC_IO.PAD_DAC1, esp.RTC_GPIO_PAD_DAC_MUX_SEL,
		esp.RTC_GPIO_PAD_DAC_FUN_SEL_Msk, esp.RTC_GPIO_PAD_DAC_FUN_IE, esp.RTC_GPIO_PAD_DAC_RUE, esp.RTC_GPIO_PAD_DAC_RDE,
		esp.RTC_GPIO_PAD_DAC_HOLD, esp.RTC_CNTL_HOLD_FORCE_PDAC1, 0},
	{machine.GPIO26, &esp.RTC_IO.PAD_DAC2, esp.RTC_GPIO_PAD_DAC_MUX_SEL,
		esp.RTC_GPIO_PAD_DAC_FUN_SEL_Msk, esp.RTC_GPIO_PAD_DAC_FUN_IE, esp.RTC_GPIO_PAD_DAC_RUE, esp.RTC_GPIO_PAD_DAC_RDE,
		esp.RTC_GPIO_PAD_DAC_HOLD, esp.RTC_CNTL_HOLD_FORCE_PDAC2, 0},
	{machine.GPIO33, &esp.RTC_IO.XTAL_32K_PAD, esp.RTC_GPIO_XTAL_32K_PAD_X32N_MUX_SEL,
		esp.RTC_GPIO_XTAL_32K_PAD_X32N_FUN_SEL_Msk, esp.RTC_GPIO_XTAL_32K_PAD_X32N_FUN_IE,
		esp.RTC_GPIO_XTAL_32K_PAD_X32N_RUE, esp.RTC_GPIO_XTAL_32K_PAD_X32N_RDE,
		esp.RTC_GPIO_XTAL_32K_PAD_X32N_HOLD, esp.RTC_CNTL_HOLD_FORCE_X32N, 0},
	{machine.GPIO32, &esp.RTC_IO.XTAL_32K_PAD, esp.RTC_GPIO_XTAL_32K_PAD_X32P_MUX_SEL,
		esp.RTC_GPIO_XTAL_32K_PAD_X32P_FUN_SEL_Msk, esp.RTC_GPIO_XTAL_32K_PAD_X32P_FUN_IE,
		esp.RTC_GPIO_XTAL_32K_PAD_X32P_RUE, esp.RTC_GPIO_XTAL_32K_PAD_X32P_RDE,
		esp.RTC_GPIO_XTAL_32K_PAD_X32P_HOLD, esp.RTC_CNTL_HOLD_FORCE_X32P, 0},
	touchPad(machine.GPIO4, &esp.RTC_IO.TOUCH_PAD0, esp.RTC_CNTL_HOLD_FORCE_TOUCH_PAD0, esp.RTC_GPIO_TOUCH_PAD0_RDE),
	touchPad(machine.GPIO0, &esp.RTC_IO.TOUCH_PAD1, esp.RTC_CNTL_HOLD_FORCE_TOUCH_PAD1, esp.RTC_GPIO_TOUCH_PAD0_RUE),
	touchPad(machine.GPIO2, &esp.RTC_IO.TOUCH_PAD2, esp.RTC_CNTL_HOLD_FORCE_TOUCH_PAD2, esp.RTC_GPIO_TOUCH_PAD0_RDE),
	touchPad(machine.GPIO15, &esp.RTC_IO.TOUCH_PAD3, esp.RTC_CNTL_HOLD_FORCE_TOUCH_PAD3, esp.RTC_GPIO_TOUCH_PAD0_RUE),
	touchPad(machine.GPIO13, &esp.RTC_IO.TOUCH_PAD4, esp.RTC_CNTL_HOLD_FORCE_TOUCH_PAD4, esp.RTC_GPIO_TOUCH_PAD0_RDE),
	touchPad(machine.GPIO12, &esp.RTC_IO.TOUCH_PAD5, esp.RTC_CNTL_HOLD_FORCE_TOUCH_PAD5, esp.RTC_GPIO_TOUCH_PAD0_RDE),
	touchPad(machine.GPIO14, &esp.RTC_IO.TOUCH_PAD6, esp.RTC_CNTL_HOLD_FORCE_TOUCH_PAD6, esp.RTC_GPIO_TOUCH_PAD0_RUE),
	touchPad(machine.GPIO27, &esp.RTC_IO.TOUCH_PAD7, esp.RTC_CNTL_HOLD_FORCE_TOUCH_PAD7, 0),
}

var (
	sleepTicks   uint64
	rtcClockDone bool
)

// touchPad is a TOUCH_PADn pad, all eight have the layout of ESP32 TRM v5.9 Register 6.53.
func touchPad(pin machine.Pin, reg *volatile.Register32, holdForce, resetPull uint32) rtcPad {
	return rtcPad{pin, reg, esp.RTC_GPIO_TOUCH_PAD0_MUX_SEL, esp.RTC_GPIO_TOUCH_PAD0_FUN_SEL_Msk,
		esp.RTC_GPIO_TOUCH_PAD0_FUN_IE, esp.RTC_GPIO_TOUCH_PAD0_RUE, esp.RTC_GPIO_TOUCH_PAD0_RDE,
		esp.RTC_GPIO_TOUCH_PAD0_HOLD, holdForce, resetPull}
}

func init() {
	// Return the pads of the last WakeOnPin to their reset state, also if Sleep was not reached.
	// Clear the wake pins first like ESP-IDF sleep_gpio.c esp_deep_sleep_wakeup_io_reset.
	r := esp.RTC_CNTL
	sel := r.GetEXT_WAKEUP1_SEL()
	r.SetEXT_WAKEUP1_SEL(0)
	for n := range rtcPads {
		if sel&(1<<n) != 0 {
			p := &rtcPads[n]
			r.HOLD_FORCE.ClearBits(p.holdForce)
			p.reg.Set(p.reg.Get()&^(p.mux|p.fun|p.ie|p.rue|p.rde|p.hold) | p.resetPull)
		}
	}
}

// WakeAfter wakes the chip d after Sleep is called, zero turns the timer off. If the RC slow
// clock cannot be measured it returns ErrTimer and the previous setting stays.
func WakeAfter(d time.Duration) error {
	if d < 0 {
		return ErrDuration
	}
	if d == 0 {
		sleepTicks = 0
		return nil
	}
	rtcClockInit()
	hz := slowClockHz()
	if hz == 0 {
		return ErrTimer
	}
	// One tick keeps the timer on, setTimer raises every sleep to minSlpVal.
	sleepTicks = max(durationTicks(d, hz), 1)
	return nil
}

// WakeOnPin wakes on GPIO0, 2, 4, 12-15, 25-27 or 32-39 at level, low only if all are low.
// The pin moves to the RTC mux now with a pull away from level, GPIO34-39 have none.
func WakeOnPin(pin machine.Pin, level bool) error {
	n := rtcPadIndex(pin)
	if n < 0 {
		return ErrPin
	}
	r := esp.RTC_CNTL
	lv := uint32(0)
	if level {
		lv = 1
	}
	sel := r.GetEXT_WAKEUP1_SEL()
	if sel != 0 && r.GetEXT_WAKEUP_CONF_EXT_WAKEUP1_LV() != lv {
		return ErrPin
	}

	// Route the pad to RTC function 0 with input, ESP-IDF sleep_modes.c ext1_wakeup_prepare.
	p := &rtcPads[n]
	pull := p.rue
	if level {
		pull = p.rde
	}
	p.reg.Set(p.reg.Get()&^(p.fun|p.rue|p.rde) | p.mux | p.ie | pull)
	r.SetEXT_WAKEUP1_SEL(sel | 1<<n)
	r.SetEXT_WAKEUP_CONF_EXT_WAKEUP1_LV(lv)
	return nil
}

// Sleep powers the chip down until a wake source fires, the wake is a reset. It returns
// ErrTimer if the RTC timer stops. For v0.0 to v1.1 see ESP32 Errata v3.1 RES-3.1, RES-3.8.
func Sleep() error {
	r := esp.RTC_CNTL

	mask := interrupt.Disable()
	rtcClockInit()
	wake := uint32(0)
	if sleepTicks > 0 {
		if !setTimer() {
			interrupt.Restore(mask)
			return ErrTimer
		}
		wake = rtcTimerTrigEn
	}
	wake |= preparePins()
	pwrctlInit()
	powerDown()
	sleepTimers()

	// Run the CPU from the crystal so the PLL can power down, ESP-IDF esp_sleep_start.
	r.SetCLK_CONF_SOC_CLK_SEL(esp.RTC_CNTL_CLK_CONF_SOC_CLK_SEL_XTAL)
	// ESP-IDF f4af9832 esp32 rtc_sleep.c:262-263 and 305-317, which sets no GPIO or SDIO reject.
	// Without those nothing rejects the sleep (ESP32 TRM v5.9 section 9.3.11).
	r.SetWAKEUP_STATE_WAKEUP_ENA(wake)
	r.SLP_REJECT_CONF.Set(esp.RTC_CNTL_SLP_REJECT_CONF_DEEP_SLP_REJECT_EN |
		esp.RTC_CNTL_SLP_REJECT_CONF_LIGHT_SLP_REJECT_EN)
	r.INT_CLR.Set(esp.RTC_CNTL_INT_CLR_SLP_REJECT | esp.RTC_CNTL_INT_CLR_SLP_WAKEUP)
	r.STATE0.SetBits(esp.RTC_CNTL_STATE0_SLEEP_EN)
	for !r.INT_RAW.HasBits(esp.RTC_CNTL_INT_RAW_SLP_REJECT | esp.RTC_CNTL_INT_RAW_SLP_WAKEUP) {
	}

	// A rejected sleep ends here.
	machine.CPUReset()
	return nil
}

func rtcPadIndex(pin machine.Pin) int {
	for n := range rtcPads {
		if rtcPads[n].pin == pin {
			return n
		}
	}
	return -1
}

// preparePins holds the wake pads through the sleep and returns their wake source,
// ESP-IDF sleep_modes.c ext1_wakeup_prepare and rtc_io_ll.h rtcio_ll_force_hold_enable.
func preparePins() uint32 {
	r := esp.RTC_CNTL
	sel := r.GetEXT_WAKEUP1_SEL()
	if sel == 0 {
		return 0
	}
	for n := range rtcPads {
		if sel&(1<<n) != 0 {
			p := &rtcPads[n]
			r.HOLD_FORCE.SetBits(p.holdForce)
			p.reg.SetBits(p.hold)
		}
	}
	r.EXT_WAKEUP1.SetBits(esp.RTC_CNTL_EXT_WAKEUP1_STATUS_CLR)
	return rtcExt1TrigEn
}

// setTimer sets the wake time from now, at least MIN_SLP_VAL ahead (ESP32 TRM v5.9 Register
// 9.10). ESP-IDF f4af9832 esp32 rtc_timer_ll.h:26-31.
func setTimer() bool {
	r := esp.RTC_CNTL
	now, ok := rtcTicks()
	if !ok {
		return false
	}
	target := now + max(sleepTicks, minSlpVal)
	r.SLP_TIMER0.Set(uint32(target))
	r.SLP_TIMER1.Set(uint32(target>>32) & esp.RTC_CNTL_SLP_TIMER1_SLP_VAL_HI_Msk)
	return true
}

// rtcClockInit trims the RC clocks and selects RC_FAST as RTC_FAST_CLK once after each
// start, as ESP-IDF does at start. The runtime sets CLK_CONF again at every start.
func rtcClockInit() {
	if rtcClockDone {
		return
	}
	rtcClockDone = true
	r := esp.RTC_CNTL
	r.SetREG_SCK_DCAP(rcSlowDcap)
	r.SetCLK_CONF_CK8M_DFREQ(rcFastDfreq)
	r.SetCLK_CONF_CK8M_DIV_SEL(rcFastDivSel)
	// ESP-IDF f4af9832 esp32 clk.c:149-150, rtc_clk_8m_enable and rtc_clk_fast_src_set.
	r.SetCLK_CONF_ENB_CK8M(0)
	r.SetTIMER1_CK8M_WAIT(rcFastEnableWait)
	busyWait(rcFastEnableDelay)
	// RC_FAST as RTC_FAST_CLK as ESP32 TRM v5.9 section 9.3.7 advises, ESP-IDF f4af9832 esp32
	// clk_tree_ll.h:76, 787 and rtc.h:61, 63.
	r.SetCLK_CONF_FAST_CLK_RTC_SEL(esp.RTC_CNTL_CLK_CONF_FAST_CLK_RTC_SEL_CK8M)
	busyWait(rtcFastSwitchDelay)
}

// busyWait spins for d, as Sleep runs with interrupts off and may run in an interrupt.
func busyWait(d time.Duration) {
	for end := time.Now().Add(d); time.Now().Before(end); {
	}
}

// sleepTimers sets the power up, wait and minimum sleep times of ESP-IDF for deep sleep.
func sleepTimers() {
	r := esp.RTC_CNTL
	r.SetTIMER5_MIN_SLP_VAL(minSlpVal)
	r.SetTIMER3_ROM_RAM_POWERUP_TIMER(blockCycles)
	r.SetTIMER3_ROM_RAM_WAIT_TIMER(blockCycles)
	r.SetTIMER3_WIFI_POWERUP_TIMER(blockCycles)
	r.SetTIMER3_WIFI_WAIT_TIMER(blockCycles)
	r.SetTIMER4_POWERUP_TIMER(blockCycles)
	r.SetTIMER4_WAIT_TIMER(blockCycles)
	r.SetTIMER4_DG_WRAP_POWERUP_TIMER(blockCycles)
	r.SetTIMER4_DG_WRAP_WAIT_TIMER(blockCycles)
	r.SetTIMER5_RTCMEM_POWERUP_TIMER(blockCycles)
	r.SetTIMER5_RTCMEM_WAIT_TIMER(blockCycles)
	r.SetTIMER1_PLL_BUF_WAIT(bufWait)
	r.SetTIMER1_XTL_BUF_WAIT(bufWait)
	r.SetTIMER1_CK8M_WAIT(bufWait)
}

// pwrctlInit clears the force bits of ESP-IDF esp32 rtc_init.c pwrctl_init that powerDown
// does not. ESP-IDF runs rtc_init at app start (cpu_start.c), TinyGo does not.
func pwrctlInit() {
	r := esp.RTC_CNTL
	r.OPTIONS0.ClearBits(esp.RTC_CNTL_OPTIONS0_BIAS_CORE_FORCE_PU | esp.RTC_CNTL_OPTIONS0_BIAS_I2C_FORCE_PU |
		esp.RTC_CNTL_OPTIONS0_BBPLL_FORCE_PU | esp.RTC_CNTL_OPTIONS0_BBPLL_I2C_FORCE_PU)
	r.OPTIONS0.SetBits(esp.RTC_CNTL_OPTIONS0_BIAS_CORE_FOLW_8M | esp.RTC_CNTL_OPTIONS0_BIAS_I2C_FOLW_8M |
		esp.RTC_CNTL_OPTIONS0_BIAS_SLEEP_FOLW_8M)
	r.ANA_CONF.ClearBits(esp.RTC_CNTL_ANA_CONF_PLLA_FORCE_PU)
	r.ANA_CONF.SetBits(esp.RTC_CNTL_ANA_CONF_PLLA_FORCE_PD)
	r.REG.ClearBits(esp.RTC_CNTL_REG_FORCE_PU | esp.RTC_CNTL_REG_DBOOST_FORCE_PU)
	r.REG.SetBits(esp.RTC_CNTL_REG_DBOOST_FORCE_PD)
	r.DIG_PWC.ClearBits(esp.RTC_CNTL_DIG_PWC_ROM0_FORCE_PU | esp.RTC_CNTL_DIG_PWC_INTER_RAM0_FORCE_PU |
		esp.RTC_CNTL_DIG_PWC_INTER_RAM1_FORCE_PU | esp.RTC_CNTL_DIG_PWC_INTER_RAM2_FORCE_PU |
		esp.RTC_CNTL_DIG_PWC_INTER_RAM3_FORCE_PU | esp.RTC_CNTL_DIG_PWC_INTER_RAM4_FORCE_PU)
	r.PWC.ClearBits(esp.RTC_CNTL_PWC_FORCE_PU | esp.RTC_CNTL_PWC_FORCE_NOISO)
	r.DIG_ISO.ClearBits(esp.RTC_CNTL_DIG_ISO_DG_WRAP_FORCE_NOISO | esp.RTC_CNTL_DIG_ISO_ROM0_FORCE_NOISO |
		esp.RTC_CNTL_DIG_ISO_INTER_RAM0_FORCE_NOISO | esp.RTC_CNTL_DIG_ISO_INTER_RAM1_FORCE_NOISO |
		esp.RTC_CNTL_DIG_ISO_INTER_RAM2_FORCE_NOISO | esp.RTC_CNTL_DIG_ISO_INTER_RAM3_FORCE_NOISO |
		esp.RTC_CNTL_DIG_ISO_INTER_RAM4_FORCE_NOISO | esp.RTC_CNTL_DIG_ISO_DG_PAD_FORCE_UNHOLD)
}

// powerDown sets the power domains and sleep voltages of ESP-IDF esp32 rtc_sleep.c
// rtc_sleep_init for deep sleep.
func powerDown() {
	r := esp.RTC_CNTL

	// Digital core, Wi-Fi, RTC memories and RTC peripherals off.
	r.DIG_ISO.ClearBits(esp.RTC_CNTL_DIG_ISO_WIFI_FORCE_NOISO | esp.RTC_CNTL_DIG_ISO_DG_PAD_FORCE_ISO |
		esp.RTC_CNTL_DIG_ISO_DG_PAD_FORCE_NOISO)
	r.DIG_PWC.ClearBits(esp.RTC_CNTL_DIG_PWC_LSLP_MEM_FORCE_PU | esp.RTC_CNTL_DIG_PWC_WIFI_FORCE_PU |
		esp.RTC_CNTL_DIG_PWC_DG_WRAP_FORCE_PU | esp.RTC_CNTL_DIG_PWC_DG_WRAP_FORCE_PD |
		esp.RTC_CNTL_DIG_PWC_ROM0_PD_EN | esp.RTC_CNTL_DIG_PWC_INTER_RAM0_PD_EN | esp.RTC_CNTL_DIG_PWC_INTER_RAM1_PD_EN |
		esp.RTC_CNTL_DIG_PWC_INTER_RAM2_PD_EN | esp.RTC_CNTL_DIG_PWC_INTER_RAM3_PD_EN | esp.RTC_CNTL_DIG_PWC_INTER_RAM4_PD_EN)
	r.DIG_PWC.SetBits(esp.RTC_CNTL_DIG_PWC_WIFI_PD_EN | esp.RTC_CNTL_DIG_PWC_DG_WRAP_PD_EN)
	r.PWC.ClearBits(esp.RTC_CNTL_PWC_SLOWMEM_FORCE_LPU | esp.RTC_CNTL_PWC_FASTMEM_FORCE_LPU |
		esp.RTC_CNTL_PWC_SLOWMEM_FORCE_PU | esp.RTC_CNTL_PWC_FASTMEM_FORCE_PU |
		esp.RTC_CNTL_PWC_SLOWMEM_FOLW_CPU | esp.RTC_CNTL_PWC_FASTMEM_FOLW_CPU |
		esp.RTC_CNTL_PWC_SLOWMEM_FORCE_NOISO | esp.RTC_CNTL_PWC_FASTMEM_FORCE_NOISO)
	r.PWC.SetBits(esp.RTC_CNTL_PWC_SLOWMEM_PD_EN | esp.RTC_CNTL_PWC_FASTMEM_PD_EN | esp.RTC_CNTL_PWC_PD_EN)

	r.OPTIONS0.ClearBits(esp.RTC_CNTL_OPTIONS0_BIAS_FORCE_NOSLEEP | esp.RTC_CNTL_OPTIONS0_BB_I2C_FORCE_PU |
		esp.RTC_CNTL_OPTIONS0_XTL_FORCE_PU)
	r.ANA_CONF.ClearBits(esp.RTC_CNTL_ANA_CONF_CKGEN_I2C_PU | esp.RTC_CNTL_ANA_CONF_PLL_I2C_PU |
		esp.RTC_CNTL_ANA_CONF_RFRX_PBUS_PU | esp.RTC_CNTL_ANA_CONF_TXRF_I2C_PU)
	r.CLK_CONF.ClearBits(esp.RTC_CNTL_CLK_CONF_CK8M_FORCE_PU)
	r.SDIO_CONF.ClearBits(esp.RTC_CNTL_SDIO_CONF_SDIO_FORCE)
	r.SDIO_CONF.SetBits(esp.RTC_CNTL_SDIO_CONF_SDIO_PD_EN)

	// Only the sleep voltages. TinyGo does not set the wake voltages, so they stay unchanged.
	r.SetREG_DBIAS_SLP(rtcDbias0V90)
	r.SetREG_DIG_DBIAS_SLP(rtcDbias0V90)
	r.SetBIAS_CONF_DBG_ATTEN(dbgAttenDefault)
}

// rtcTicks reads the 48 bit RTC timer, ESP-IDF f4af9832 esp32 rtc_timer_ll.h:51-72.
// TIME_VALID stays off only if RTC_SLOW_CLK stopped, then ok is false (ESP-IDF only logs it).
func rtcTicks() (ticks uint64, ok bool) {
	r := esp.RTC_CNTL
	r.SetTIME_UPDATE(1)
	deadline := time.Now().Add(rtcValidTimeout)
	for r.GetTIME_UPDATE_TIME_VALID() == 0 {
		if !time.Now().Before(deadline) {
			return 0, false
		}
	}
	r.INT_CLR.Set(esp.RTC_CNTL_INT_CLR_TIME_VALID)
	return uint64(r.GetTIME1_TIME_HI())<<32 | uint64(r.GetTIME0()), true
}

// slowClockHz measures RC_SLOW_CLK against the crystal, 0 if that fails. RDY shows the last
// result right after START, so it waits like ESP-IDF f4af9832 esp32 rtc_time.c:88-95.
func slowClockHz() uint64 {
	t := esp.TIMG0
	t.SetRTCCALICFG_RTC_CALI_CLK_SEL(calRCSlow)
	t.SetRTCCALICFG_RTC_CALI_START_CYCLING(0)
	t.SetRTCCALICFG_RTC_CALI_MAX(slowCalCycles)
	t.SetRTCCALICFG_RTC_CALI_START(0)
	t.SetRTCCALICFG_RTC_CALI_START(1)

	expected := slowCalCycles * time.Second / rcSlowHz
	busyWait(expected)
	deadline := time.Now().Add(expected)
	for t.GetRTCCALICFG_RTC_CALI_RDY() == 0 && time.Now().Before(deadline) {
	}
	cal := uint64(0)
	if t.GetRTCCALICFG_RTC_CALI_RDY() != 0 {
		cal = uint64(t.GetRTCCALICFG1_RTC_CALI_VALUE())
	}
	t.SetRTCCALICFG_RTC_CALI_START(0)
	if cal == 0 {
		return 0
	}
	return xtalHz * slowCalCycles / cal
}
