//go:build esp32c5

package machine

import (
	"device/esp"
	"runtime/interrupt"
	"runtime/volatile"
	"sync"
	"unsafe"
)

const deviceName = esp.Device

// The ROM loads the app image from flash offset 0x2000.
// See ESP-IDF components/bootloader/Kconfig.projbuild BOOTLOADER_OFFSET_IN_FLASH.
const flashImageOffset = 0x2000

// sigGPIOOut is SIG_GPIO_OUT_IDX in ESP-IDF soc/esp32c5/include/soc/gpio_sig_map.h.
const sigGPIOOut = 256
const maxPin = 29

// CPU interrupts 1 and 6 are reserved.
// See ESP-IDF esp_hw_support/port/esp32c5/esp_cpu_intr.c.
const (
	cpuInterruptFromPin   = 11
	cpuInterruptFromUART0 = 13
	cpuInterruptFromUART1 = 14
)

// The interrupt matrix takes the CLIC source, which is the CPU interrupt plus 16.
// See CLIC_EXT_INTR_NUM_OFFSET in ESP-IDF soc/esp32c5/include/soc/clic_reg.h.
const cpuInterruptMapOffset = 16

// interruptMap returns the interrupt matrix register of an interrupt source.
func interruptMap(irq int) *volatile.Register32 {
	return (*volatile.Register32)(unsafe.Add(unsafe.Pointer(&esp.INTERRUPT_CORE0.CORE_0_INTR_MAP0), irq*4))
}

// CPUFrequency returns the current CPU frequency of the chip.
// Currently it is a fixed frequency but it may allow changing in the future.
func CPUFrequency() uint32 {
	return 240e6 // 240MHz
}

const (
	PinOutput PinMode = iota
	PinInput
	PinInputPullup
	PinInputPulldown
	PinAnalog
)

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
)

// ADC1 channels 0 to 5 are on GPIO1 to GPIO6.
const (
	ADC0 Pin = GPIO1
	ADC1 Pin = GPIO2
	ADC2 Pin = GPIO3
	ADC3 Pin = GPIO4
	ADC4 Pin = GPIO5
	ADC5 Pin = GPIO6
)

type PinChange uint8

// Pin change interrupt constants for SetInterrupt.
const (
	PinRising PinChange = iota + 1
	PinFalling
	PinToggle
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
	p.outFunc().Set(sigGPIOOut)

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
	if signal == sigGPIOOut {
		return
	}
	if config.Mode == PinOutput {
		p.outFunc().Set(signal)
	} else {
		inFunc(signal).Set(esp.GPIO_FUNC_IN_SEL_CFG_SEL | uint32(p))
	}
}

// outFunc returns the FUNCx_OUT_SEL_CFG register used for configuring the
// output function selection.
func (p Pin) outFunc() *volatile.Register32 {
	return (*volatile.Register32)(unsafe.Add(unsafe.Pointer(&esp.GPIO.FUNC0_OUT_SEL_CFG), uintptr(p)*4))
}

func (p Pin) pinReg() *volatile.Register32 {
	return (*volatile.Register32)(unsafe.Add(unsafe.Pointer(&esp.GPIO.PIN0), uintptr(p)*4))
}

// inFunc returns the FUNCy_IN_SEL_CFG register used for configuring the input
// function selection.
func inFunc(signal uint32) *volatile.Register32 {
	return (*volatile.Register32)(unsafe.Add(unsafe.Pointer(&esp.GPIO.FUNC0_IN_SEL_CFG), uintptr(signal)*4))
}

// mux returns the I/O mux configuration register corresponding to the given
// GPIO pin.
func (p Pin) mux() *volatile.Register32 {
	return (*volatile.Register32)(unsafe.Add(unsafe.Pointer(&esp.IO_MUX.GPIO0), uintptr(p)*4))
}

// pin returns the PIN register corresponding to the given GPIO pin.
func (p Pin) pin() *volatile.Register32 {
	return (*volatile.Register32)(unsafe.Add(unsafe.Pointer(&esp.GPIO.PIN0), uintptr(p)*4))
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

// Return the register and mask to enable a given GPIO pin. This can be used to
// implement bit-banged drivers.
//
// Warning: only use this on an output pin!
func (p Pin) PortMaskSet() (*uint32, uint32) {
	reg, mask := p.portMaskSet()
	return &reg.Reg, mask
}

// Return the register and mask to disable a given GPIO pin. This can be used to
// implement bit-banged drivers.
//
// Warning: only use this on an output pin!
func (p Pin) PortMaskClear() (*uint32, uint32) {
	reg, mask := p.portMaskClear()
	return &reg.Reg, mask
}

func (p Pin) portMaskSet() (*volatile.Register32, uint32) {
	return &esp.GPIO.OUT_W1TS, 1 << p
}

func (p Pin) portMaskClear() (*volatile.Register32, uint32) {
	return &esp.GPIO.OUT_W1TC, 1 << p
}

// SetInterrupt sets an interrupt to be executed when a particular pin changes
// state. The pin should already be configured as an input, including a pull up
// or down if no external pull is provided.
//
// You can pass a nil func to unset the pin change interrupt. If you do so,
// the change parameter is ignored and can be set to any value (such as 0).
// If the pin is already configured with a callback, you must first unset
// this pins interrupt before you can set a new callback.
func (p Pin) SetInterrupt(change PinChange, callback func(Pin)) (err error) {
	if p >= maxPin {
		return ErrInvalidInputPin
	}

	if callback == nil {
		// Disable this pin interrupt
		p.pin().ClearBits(esp.GPIO_PIN_INT_TYPE_Msk | esp.GPIO_PIN_INT_ENA_Msk)

		if pinCallbacks[p] != nil {
			pinCallbacks[p] = nil
		}
		return nil
	}

	if pinCallbacks[p] != nil {
		// The pin was already configured.
		// To properly re-configure a pin, unset it first and set a new
		// configuration.
		return ErrNoPinChangeChannel
	}
	pinCallbacks[p] = callback

	onceSetupPinInterrupt.Do(func() {
		err = setupPinInterrupt()
	})
	if err != nil {
		return err
	}

	p.pin().Set(
		(p.pin().Get() & ^uint32(esp.GPIO_PIN_INT_TYPE_Msk|esp.GPIO_PIN_INT_ENA_Msk)) |
			uint32(change)<<esp.GPIO_PIN_INT_TYPE_Pos | uint32(1)<<esp.GPIO_PIN_INT_ENA_Pos)

	return nil
}

var (
	pinCallbacks          [maxPin]func(Pin)
	onceSetupPinInterrupt sync.Once
)

func setupPinInterrupt() error {
	interruptMap(esp.IRQ_GPIO).Set(cpuInterruptFromPin + cpuInterruptMapOffset)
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

const uartClockFreq = 48_000_000 // XTAL_CLK, PCR SCLK_SEL 0. See ESP-IDF hal/esp32c5/include/hal/uart_ll.h uart_ll_set_sclk.
const uartSclkSel = 0

func busFor(bus *esp.UART_Type) registerSet {
	switch bus {
	case esp.UART0:
		return registerSet{
			cpuInterrupt:     cpuInterruptFromUART0 + cpuInterruptMapOffset,
			interruptMapReg:  interruptMap(esp.IRQ_UART0),
			gpioMatrixSignal: 6,
		}
	case esp.UART1:
		return registerSet{
			cpuInterrupt:     cpuInterruptFromUART1 + cpuInterruptMapOffset,
			interruptMapReg:  interruptMap(esp.IRQ_UART1),
			gpioMatrixSignal: 9,
		}
	default:
		return registerSet{}
	}
}

func uartEnableTX(pin Pin) {}

// GetRNG returns 32-bit random numbers from the ESP32-C5 true random number generator.
// See ESP-IDF bootloader_support/src/bootloader_random_esp32c5.c.
func GetRNG() (ret uint32, err error) {
	if esp.LPPERI.GetRNG_CFG_RNG_SAMPLE_ENABLE() == 0 {
		esp.LPPERI.SetCLK_EN_RNG_CK_EN(1)
		esp.LP_CLKRST.SetCLK_TO_HP_ICG_HP_FOSC(1)
		esp.LPPERI.SetRNG_CFG_RNG_SAMPLE_ENABLE(1)
		esp.LPPERI.SetRNG_CFG_RTC_TIMER_EN(3)
		esp.LPPERI.SetRNG_CFG_RNG_TIMER_EN(1)
	}
	return esp.LPPERI.GetRNG_DATA(), nil
}

// ResetReasonRaw returns the chip specific reset code.
func ResetReasonRaw() uint32 {
	return esp.LP_CLKRST.GetRESET_CAUSE()
}

//export tinygo_esp32c5_restart
func esp32c5Restart()

// cpuReset moves the CPU to XTAL and resets it, as ESP-IDF esp_restart_noos does.
// A system reset left the ROM hung on the next boot until a chip reset.
func cpuReset() {
	esp.PCR.SetCPU_FREQ_CONF_CPU_DIV_NUM(0)
	esp.PCR.SetAHB_FREQ_CONF_AHB_DIV_NUM(0)
	esp.PCR.SetSYSCLK_CONF_SOC_CLK_SEL(0)
	esp.PCR.SetBUS_CLK_UPDATE_BUS_CLOCK_UPDATE(1)
	for esp.PCR.GetBUS_CLK_UPDATE_BUS_CLOCK_UPDATE() != 0 {
	}
	esp32c5Restart()
}
