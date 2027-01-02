//go:build rp2040

package machine

import (
	"device/rp2"
)

const (
	cpuFreq     = 200 * MHz
	initUnreset = rp2.RESETS_RESET_ADC |
		rp2.RESETS_RESET_RTC |
		rp2.RESETS_RESET_SPI0 |
		rp2.RESETS_RESET_SPI1 |
		rp2.RESETS_RESET_UART0 |
		rp2.RESETS_RESET_UART1 |
		rp2.RESETS_RESET_USBCTRL
	initDontReset = rp2.RESETS_RESET_IO_QSPI |
		rp2.RESETS_RESET_PADS_QSPI |
		rp2.RESETS_RESET_PLL_USB |
		rp2.RESETS_RESET_USBCTRL |
		rp2.RESETS_RESET_SYSCFG |
		rp2.RESETS_RESET_PLL_SYS
)

const (
	PinOutput PinMode = iota
	PinInput
	PinInputPulldown
	PinInputPullup
	PinAnalog
	PinUART
	PinPWM
	PinI2C
	PinSPI
	PinPIO0
	PinPIO1
)

// Analog pins on RP2040.
const (
	ADC0 Pin = GPIO26
	ADC1 Pin = GPIO27
	ADC2 Pin = GPIO28
	ADC3 Pin = GPIO29

	thermADC = 30
)

const (
	clkGPOUT0 clockIndex = iota // GPIO Muxing 0
	clkGPOUT1                   // GPIO Muxing 1
	clkGPOUT2                   // GPIO Muxing 2
	clkGPOUT3                   // GPIO Muxing 3
	clkRef                      // Watchdog and timers reference clock
	clkSys                      // Processors, bus fabric, memory, memory mapped registers
	clkPeri                     // Peripheral clock for UART and SPI
	clkUSB                      // USB clock
	clkADC                      // ADC clock
	clkRTC                      // Real time clock
	numClocks
)

func calcClockDiv(srcFreq, freq uint32) uint32 {
	// Div register is 24.8 int.frac divider so multiply by 2^8 (left shift by 8)
	return uint32((uint64(srcFreq) << 8) / uint64(freq))
}

// validPins confirms that the SPI pin selection is a legitimate one
// for the the 2040 chip.
func (spi *SPI) validPins(config SPIConfig) error {
	var okSDI, okSDO, okSCK bool
	switch spi.Bus {
	case rp2.SPI0:
		okSDI = config.SDI == NoPin || config.SDI == 0 || config.SDI == 4 || config.SDI == 16 || config.SDI == 20
		okSDO = config.SDO == 3 || config.SDO == 7 || config.SDO == 19 || config.SDO == 23
		okSCK = config.SCK == 2 || config.SCK == 6 || config.SCK == 18 || config.SCK == 22
	case rp2.SPI1:
		okSDI = config.SDI == NoPin || config.SDI == 8 || config.SDI == 12 || config.SDI == 24 || config.SDI == 28
		okSDO = config.SDO == 11 || config.SDO == 15 || config.SDO == 27
		okSCK = config.SCK == 10 || config.SCK == 14 || config.SCK == 26
	}
	switch {
	case !okSDI:
		return errSPIInvalidSDI
	case !okSDO:
		return errSPIInvalidSDO
	case !okSCK:
		return errSPIInvalidSCK
	}
	return nil
}

// Configure configures the gpio pin as per mode.
func (p Pin) Configure(config PinConfig) {
	if p == NoPin {
		return
	}
	p.init()
	mask := uint32(1) << p
	switch config.Mode {
	case PinOutput:
		rp2.GPIOSetFunction(uint8(p), rp2.IO_BANK0_GPIO_CTRL_FUNCSEL_SIO)
		rp2.SIO.GPIO_OE_SET.Set(mask)
	case PinInput:
		rp2.GPIOSetFunction(uint8(p), rp2.IO_BANK0_GPIO_CTRL_FUNCSEL_SIO)
		rp2.GPIOSetPulls(uint8(p), false, false)
	case PinInputPulldown:
		rp2.GPIOSetFunction(uint8(p), rp2.IO_BANK0_GPIO_CTRL_FUNCSEL_SIO)
		rp2.GPIOSetPulls(uint8(p), false, true)
	case PinInputPullup:
		rp2.GPIOSetFunction(uint8(p), rp2.IO_BANK0_GPIO_CTRL_FUNCSEL_SIO)
		rp2.GPIOSetPulls(uint8(p), true, false)
	case PinAnalog:
		rp2.GPIOSetFunction(uint8(p), rp2.IO_BANK0_GPIO_CTRL_FUNCSEL_NULL)
		rp2.GPIOSetPulls(uint8(p), false, false)
	case PinUART:
		rp2.GPIOSetFunction(uint8(p), rp2.IO_BANK0_GPIO_CTRL_FUNCSEL_UART)
	case PinPWM:
		rp2.GPIOSetFunction(uint8(p), rp2.IO_BANK0_GPIO_CTRL_FUNCSEL_PWM)
	case PinI2C:
		// IO config according to 4.3.1.3 of rp2040 datasheet.
		rp2.GPIOSetFunction(uint8(p), rp2.IO_BANK0_GPIO_CTRL_FUNCSEL_I2C)
		rp2.GPIOSetPulls(uint8(p), true, false)
		p.setSchmitt(true)
		p.setSlew(false)
	case PinSPI:
		rp2.GPIOSetFunction(uint8(p), rp2.IO_BANK0_GPIO_CTRL_FUNCSEL_SPI)
	case PinPIO0:
		rp2.GPIOSetFunction(uint8(p), rp2.IO_BANK0_GPIO_CTRL_FUNCSEL_PIO0)
	case PinPIO1:
		rp2.GPIOSetFunction(uint8(p), rp2.IO_BANK0_GPIO_CTRL_FUNCSEL_PIO1)
	}
}

var (
	timer = timerType{rp2.TIMER}
)

// Enable or disable a specific interrupt on the executing core.
// num is the interrupt number which must be in [0,31].
func irqSet(num uint32, enabled bool) {
	if num > rp2.IRQ_max {
		return
	}
	irqSetMask(1<<num, enabled)
}

func irqSetMask(mask uint32, enabled bool) {
	if enabled {
		// Clear pending before enable
		// (if IRQ is actually asserted, it will immediately re-pend)
		rp2.PPB.NVIC_ICPR.Set(mask)
		rp2.PPB.NVIC_ISER.Set(mask)
	} else {
		rp2.PPB.NVIC_ICER.Set(mask)
	}
}

func (clks *clocksType) initRTC() {
	// clkRTC = pllUSB (48MHz) / 1024 = 46875Hz
	crtc := clks.clock(clkRTC)
	crtc.configure(0, // No GLMUX
		rp2.CLOCKS_CLK_RTC_CTRL_AUXSRC_CLKSRC_PLL_USB,
		48*MHz,
		46875)
}

func (clks *clocksType) initTicks() {} // No ticks on RP2040

// startWatchdogTick starts the watchdog tick.
// cycles needs to be a divider that when applied to the xosc input,
// produces a 1MHz clock. So if the xosc frequency is 12MHz,
// this will need to be 12.
func startWatchdogTick(cycles uint32) {
	rp2.WATCHDOG.TICK.Set(cycles | rp2.WATCHDOG_TICK_ENABLE)
}

func adjustCoreVoltage() bool {
	if cpuFreq <= 133*MHz {
		return false
	}
	// The rp2040 is certified to run at 200MHz with the
	// core voltage set to 1150mV.
	rp2.VREG_AND_CHIP_RESET.SetVREG_VSEL(rp2.VREG_AND_CHIP_RESET_VREG_VSEL_V1_15)
	return true
}
