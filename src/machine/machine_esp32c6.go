//go:build esp32c6

package machine

import (
	"device/esp"
	"runtime/interrupt"
	"runtime/volatile"
)

const deviceName = esp.Device

// The app image header is at the start of flash.
const flashImageOffset = 0
const maxPin = 31
const cpuInterruptFromPin = 6

// CPU interrupts 3, 4 and 7 are bound to the CLINT and cannot be used.
// See ESP-IDF esp_hw_support/port/esp32c6/esp_cpu_intr.c.
const (
	cpuInterruptFromUART0 = 13
	cpuInterruptFromUART1 = 14
)

// The interrupt matrix takes the CPU interrupt number.
const cpuInterruptMapOffset = 0

// interruptMap returns the interrupt matrix register of an interrupt source.
func interruptMap(irq int) *volatile.Register32 {
	return &esp.INTERRUPT_CORE0.CORE_0_INTR_MAP[irq]
}

// CPUFrequency returns the current CPU frequency of the chip.
// Currently it is a fixed frequency but it may allow changing in the future.
func CPUFrequency() uint32 {
	return 160e6 // 160MHz
}

const (
	GPIO0  Pin = 0
	GPIO1  Pin = 1
	GPIO2  Pin = 2
	GPIO3  Pin = 3
	GPIO4  Pin = 4
	GPIO5  Pin = 5
	GPIO6  Pin = 6
	GPIO7  Pin = 7
	GPIO8  Pin = 8
	GPIO9  Pin = 9
	GPIO10 Pin = 10
	GPIO11 Pin = 11
	GPIO12 Pin = 12
	GPIO13 Pin = 13
	GPIO14 Pin = 14
	GPIO15 Pin = 15
	GPIO16 Pin = 16
	GPIO17 Pin = 17
	GPIO18 Pin = 18
	GPIO19 Pin = 19
	GPIO20 Pin = 20
	GPIO21 Pin = 21
	GPIO22 Pin = 22
	GPIO23 Pin = 23
	GPIO24 Pin = 24
	GPIO25 Pin = 25
	GPIO26 Pin = 26
	GPIO27 Pin = 27
	GPIO28 Pin = 28
	GPIO29 Pin = 29
	GPIO30 Pin = 30
)

const (
	ADC0 Pin = GPIO0
	ADC1 Pin = GPIO1
	ADC2 Pin = GPIO2
	ADC3 Pin = GPIO3
	ADC4 Pin = GPIO4
	ADC5 Pin = GPIO5
	ADC6 Pin = GPIO6
)

// Configure this pin with the given configuration.
func (p Pin) Configure(config PinConfig) {
	if p == NoPin {
		// This simplifies pin configuration in peripherals such as SPI.
		return
	}

	var muxConfig uint32

	// Configure this pin as a GPIO pin.
	const function = 1 // function 1 is GPIO for every pin
	muxConfig |= function << esp.IO_MUX_GPIO_MCU_SEL_Pos

	// FUN_IE: disable for PinAnalog (high-Z for ADC)
	if config.Mode != PinAnalog {
		muxConfig |= esp.IO_MUX_GPIO_FUN_IE
	}

	// Set drive strength: 0 is lowest, 3 is highest.
	muxConfig |= 2 << esp.IO_MUX_GPIO_FUN_DRV_Pos

	// Select pull mode (no pulls for PinAnalog).
	if config.Mode == PinInputPullup {
		muxConfig |= esp.IO_MUX_GPIO_FUN_WPU
	} else if config.Mode == PinInputPulldown {
		muxConfig |= esp.IO_MUX_GPIO_FUN_WPD
	}

	// Configure the pad with the given IO mux configuration.
	p.mux().Set(muxConfig)

	// Set the output signal to the simple GPIO output.
	p.outFunc().Set(0x80)

	switch config.Mode {
	case PinOutput:
		// Set the 'output enable' bit.
		esp.GPIO.ENABLE_W1TS.Set(1 << p)
	case PinInput, PinInputPullup, PinInputPulldown, PinAnalog:
		// Clear the 'output enable' bit.
		esp.GPIO.ENABLE_W1TC.Set(1 << p)
	}
}

// configure is the same as Configure, but allows setting a specific GPIO matrix signal.
func (p Pin) configure(config PinConfig, signal uint32) {
	p.Configure(config)
	if signal == 256 {
		return
	}
	if config.Mode == PinOutput {
		p.outFunc().Set(signal)
	} else {
		inFunc(signal).Set(esp.GPIO_FUNC_IN_SEL_CFG_SEL | uint32(p))
	}
}

// Set the pin to high or low.
// Warning: only use this on an output pin!
func (p Pin) Set(value bool) {
	if value {
		reg, mask := p.portMaskSet()
		reg.Set(mask)
	} else {
		reg, mask := p.portMaskClear()
		reg.Set(mask)
	}
}

// Get returns the current value of a GPIO pin when configured as an input or as
// an output.
func (p Pin) Get() bool {
	reg := &esp.GPIO.IN
	return (reg.Get()>>p)&1 > 0
}

func (p Pin) portMaskSet() (*volatile.Register32, uint32) {
	return &esp.GPIO.OUT_W1TS, 1 << p
}

func (p Pin) portMaskClear() (*volatile.Register32, uint32) {
	return &esp.GPIO.OUT_W1TC, 1 << p
}

func setupPinInterrupt() error {
	esp.INTERRUPT_CORE0.CORE_0_INTR_MAP[esp.IRQ_GPIO].Set(cpuInterruptFromPin)
	return interrupt.New(cpuInterruptFromPin, func(interrupt.Interrupt) {
		status := esp.GPIO.STATUS.Get()
		// Clear before processing so new edges during callbacks are not lost.
		esp.GPIO.STATUS_W1TC.Set(status)
		for i, mask := 0, uint32(1); i < maxPin; i, mask = i+1, mask<<1 {
			if (status&mask) != 0 && pinCallbacks[i] != nil {
				pinCallbacks[i](Pin(i))
			}
		}
	}).Enable()
}

const uartClockFreq = 80_000_000 // PLL_F80M_CLK, PCR SCLK_SEL 1. See ESP-IDF hal/esp32c6/include/hal/uart_ll.h uart_ll_set_sclk.
const uartSclkSel = 1

func busFor(bus *esp.UART_Type) registerSet {
	switch bus {
	case esp.UART0:
		return registerSet{
			cpuInterrupt:     cpuInterruptFromUART0,
			interruptMapReg:  &esp.INTERRUPT_CORE0.CORE_0_INTR_MAP[esp.IRQ_UART0],
			gpioMatrixSignal: 6,
		}
	case esp.UART1:
		return registerSet{
			cpuInterrupt:     cpuInterruptFromUART1,
			interruptMapReg:  &esp.INTERRUPT_CORE0.CORE_0_INTR_MAP[esp.IRQ_UART1],
			gpioMatrixSignal: 9,
		}
	default:
		return registerSet{}
	}
}

func uartEnableTX(pin Pin) {}

// GetRNG returns 32-bit random numbers from the ESP32-C6 true random number generator.
// The noise sources are RC_FAST_CLK and the SAR ADC, ESP32-C6 TRM v1.1 chapter 22.
func GetRNG() (ret uint32, err error) {
	if esp.LP_PERI.GetCLK_EN_RNG_CK_EN() == 0 {
		esp.LP_PERI.SetCLK_EN_RNG_CK_EN(1)
	}
	if esp.LP_CLKRST.GetCLK_TO_HP_ICG_HP_FOSC() == 0 {
		esp.LP_CLKRST.SetCLK_TO_HP_ICG_HP_FOSC(1)
	}
	if esp.PCR.GetSARADC_CLKM_CONF_SARADC_CLKM_EN() == 0 {
		esp.PCR.SetSARADC_CONF_SARADC_REG_CLK_EN(1)
		esp.PCR.SetSARADC_CLKM_CONF_SARADC_CLKM_EN(1)
	}
	return esp.LP_PERI.GetRNG_DATA(), nil
}

const spiClockFreq = 80_000_000 // PLL_F80M, PCR SPI2_CLKM_SEL 1. See ESP-IDF hal/esp32c6/include/hal/spi_ll.h spi_ll_set_clk_source.

// GPIO matrix signals, from ESP-IDF soc/esp32c6/include/soc/gpio_sig_map.h.
const (
	FSPICLK_IN_IDX  = uint32(63)
	FSPICLK_OUT_IDX = uint32(63)
	FSPIQ_IN_IDX    = uint32(64)
	FSPIQ_OUT_IDX   = uint32(64)
	FSPID_IN_IDX    = uint32(65)
	FSPID_OUT_IDX   = uint32(65)
	FSPIHD_IN_IDX   = uint32(66)
	FSPIHD_OUT_IDX  = uint32(66)
	FSPIWP_IN_IDX   = uint32(67)
	FSPIWP_OUT_IDX  = uint32(67)
	FSPICS0_IN_IDX  = uint32(68)
	FSPICS0_OUT_IDX = uint32(68)
	FSPICS1_OUT_IDX = uint32(101)
	FSPICS2_OUT_IDX = uint32(102)
	FSPICS3_OUT_IDX = uint32(103)
	FSPICS4_OUT_IDX = uint32(104)
	FSPICS5_OUT_IDX = uint32(105)
)

// enableSPIClock enables and resets the clock of an SPI bus.
func enableSPIClock(bus *esp.SPI2_Type) {
	switch bus {
	case esp.SPI2:
		esp.PCR.SetSPI2_CONF_SPI2_CLK_EN(1)
		esp.PCR.SetSPI2_CONF_SPI2_RST_EN(1)
		esp.PCR.SetSPI2_CONF_SPI2_RST_EN(0)
		esp.PCR.SetSPI2_CLKM_CONF_SPI2_CLKM_SEL(1)
		esp.PCR.SetSPI2_CLKM_CONF_SPI2_CLKM_EN(1)
	}
}

// ResetReasonRaw returns the chip specific reset code.
func ResetReasonRaw() uint32 {
	return esp.LP_CLKRST.GetRESET_CAUSE()
}
