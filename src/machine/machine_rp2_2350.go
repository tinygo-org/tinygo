//go:build rp2350

package machine

import (
	"device/rp2"
)

const (
	cpuFreq     = 150 * MHz
	initUnreset = rp2.RESETS_RESET_ADC |
		rp2.RESETS_RESET_SPI0 |
		rp2.RESETS_RESET_SPI1 |
		rp2.RESETS_RESET_UART0 |
		rp2.RESETS_RESET_UART1 |
		rp2.RESETS_RESET_USBCTRL
	initDontReset = rp2.RESETS_RESET_USBCTRL |
		rp2.RESETS_RESET_SYSCFG |
		rp2.RESETS_RESET_PLL_USB |
		rp2.RESETS_RESET_PLL_SYS |
		rp2.RESETS_RESET_PADS_QSPI |
		rp2.RESETS_RESET_IO_QSPI |
		rp2.RESETS_RESET_JTAG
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
	PinPIO2
)

const (
	clkGPOUT0 clockIndex = iota // GPIO Muxing 0
	clkGPOUT1                   // GPIO Muxing 1
	clkGPOUT2                   // GPIO Muxing 2
	clkGPOUT3                   // GPIO Muxing 3
	clkRef                      // Watchdog and timers reference clock
	clkSys                      // Processors, bus fabric, memory, memory mapped registers
	clkPeri                     // Peripheral clock for UART and SPI
	ClkHSTX                     // High speed interface
	clkUSB                      // USB clock
	clkADC                      // ADC clock
	numClocks
)

func calcClockDiv(srcFreq, freq uint32) uint32 {
	// Div register is 4.16 int.frac divider so multiply by 2^16 (left shift by 16)
	return uint32((uint64(srcFreq) << 16) / uint64(freq))
}

// Configure configures the gpio pin as per mode.
func (p Pin) Configure(config PinConfig) {
	if p == NoPin {
		return
	}
	p.init()

	// GPIOSetFunction releases the pad, so the other settings come first.
	switch config.Mode {
	case PinOutput:
		if is48Pin && p >= 32 {
			mask := uint32(1) << (p % 32)
			rp2.SIO.GPIO_HI_OE_SET.Set(mask)
		} else {
			mask := uint32(1) << p
			rp2.SIO.GPIO_OE_SET.Set(mask)
		}
		rp2.GPIOSetFunction(uint8(p), rp2.IO_BANK0_GPIO_CTRL_FUNCSEL_SIO)
	case PinInput:
		rp2.GPIOSetPulls(uint8(p), false, false)
		rp2.GPIOSetFunction(uint8(p), rp2.IO_BANK0_GPIO_CTRL_FUNCSEL_SIO)
	case PinInputPulldown:
		rp2.GPIOSetPulls(uint8(p), false, true)
		rp2.GPIOSetFunction(uint8(p), rp2.IO_BANK0_GPIO_CTRL_FUNCSEL_SIO)
	case PinInputPullup:
		rp2.GPIOSetPulls(uint8(p), true, false)
		rp2.GPIOSetFunction(uint8(p), rp2.IO_BANK0_GPIO_CTRL_FUNCSEL_SIO)
	case PinAnalog:
		rp2.GPIOSetPulls(uint8(p), false, false)
		rp2.GPIOSetFunction(uint8(p), rp2.IO_BANK0_GPIO_CTRL_FUNCSEL_NULL)
		// Disable digital input.
		p.padCtrl().ClearBits(rp2.PADS_BANK0_GPIO_IE)
	case PinUART:
		rp2.GPIOSetFunction(uint8(p), rp2.IO_BANK0_GPIO_CTRL_FUNCSEL_UART)
	case PinPWM:
		rp2.GPIOSetFunction(uint8(p), rp2.IO_BANK0_GPIO_CTRL_FUNCSEL_PWM)
	case PinI2C:
		// IO config according to 4.3.1.3 of rp2040 datasheet.
		rp2.GPIOSetPulls(uint8(p), true, false)
		p.setSchmitt(true)
		p.setSlew(false)
		rp2.GPIOSetFunction(uint8(p), rp2.IO_BANK0_GPIO_CTRL_FUNCSEL_I2C)
	case PinSPI:
		rp2.GPIOSetFunction(uint8(p), rp2.IO_BANK0_GPIO_CTRL_FUNCSEL_SPI)
	case PinPIO0:
		rp2.GPIOSetFunction(uint8(p), rp2.IO_BANK0_GPIO_CTRL_FUNCSEL_PIO0)
	case PinPIO1:
		rp2.GPIOSetFunction(uint8(p), rp2.IO_BANK0_GPIO_CTRL_FUNCSEL_PIO1)
	case PinPIO2:
		rp2.GPIOSetFunction(uint8(p), rp2.IO_BANK0_GPIO_CTRL_FUNCSEL_PIO2)
	}
}

var (
	timer = timerType{rp2.TIMER0}
)

// Enable or disable a specific interrupt on the executing core.
// num is the interrupt number which must be in [0,rp2.IRQ_max].
func irqSet(num uint32, enabled bool) {
	if num > rp2.IRQ_max {
		return
	}

	register_index := num / 32
	var mask uint32 = 1 << (num % 32)

	if enabled {
		// Clear pending before enable
		//(if IRQ is actually asserted, it will immediately re-pend)
		rp2.PPB.NVIC_ICPR[register_index].Set(mask)
		rp2.PPB.NVIC_ISER[register_index].Set(mask)
	} else {
		rp2.PPB.NVIC_ICER[register_index].Set(mask)
	}
}

func (clks *clocksType) initRTC() {} // No RTC on RP2350.

func (clks *clocksType) initTicks() {
	rp2.TICKS.SetTIMER0_CTRL_ENABLE(0)
	rp2.TICKS.SetTIMER0_CYCLES(12)
	rp2.TICKS.SetTIMER0_CTRL_ENABLE(1)
}

// startWatchdogTick starts the watchdog tick.
// On RP2040, the watchdog contained a tick generator used to generate a 1μs tick for the watchdog. This was also
// distributed to the system timer. On RP2350, the watchdog instead takes a tick input from the system-level ticks block. See Section 8.5.
func startWatchdogTick(cycles uint32) {
	rp2.TICKS.SetWATCHDOG_CTRL_ENABLE(0)
	rp2.TICKS.SetWATCHDOG_CYCLES(cycles)
	rp2.TICKS.SetWATCHDOG_CTRL_ENABLE(1)
}

func adjustCoreVoltage() bool {
	return false
}
