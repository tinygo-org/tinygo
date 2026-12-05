//go:build esp32s3

package machine

import (
	"device/esp"
	"runtime/interrupt"
)

func init() {
	UART2.interrupt = interrupt.New(cpuInterruptFromUART2, _UART2.serveInterrupt)
}

var (
	UART2  = &_UART2
	_UART2 = UART{Bus: esp.UART2, Buffer: NewRingBuffer()}
)

const uartClockFreq = 80_000_000 // APB_CLK, SCLK_SEL 1. See ESP-IDF hal/esp32s3/include/hal/uart_ll.h uart_ll_set_sclk.

// Free level-triggered CPU interrupts. See ESP-IDF
// esp_hw_support/port/esp32s3/esp_cpu_intr.c.
const (
	cpuInterruptFromUART0 = 1
	cpuInterruptFromUART1 = 2
	cpuInterruptFromUART2 = 5
)

// busFor gives the registers of a UART. The GPIO matrix signals are from ESP-IDF
// soc/esp32s3/include/soc/gpio_sig_map.h.
func busFor(bus *esp.UART_Type) registerSet {
	switch bus {
	case esp.UART0:
		return registerSet{
			cpuInterrupt:     cpuInterruptFromUART0,
			interruptMapReg:  &esp.INTERRUPT_CORE0.CORE_0_INTR_MAP[esp.IRQ_UART0],
			clockReg:         &esp.SYSTEM.PERIP_CLK_EN0,
			resetReg:         &esp.SYSTEM.PERIP_RST_EN0,
			uartClockBitMask: esp.SYSTEM_PERIP_CLK_EN0_UART_CLK_EN,
			gpioMatrixSignal: 12,
		}
	case esp.UART1:
		return registerSet{
			cpuInterrupt:     cpuInterruptFromUART1,
			interruptMapReg:  &esp.INTERRUPT_CORE0.CORE_0_INTR_MAP[esp.IRQ_UART1],
			clockReg:         &esp.SYSTEM.PERIP_CLK_EN0,
			resetReg:         &esp.SYSTEM.PERIP_RST_EN0,
			uartClockBitMask: esp.SYSTEM_PERIP_CLK_EN0_UART1_CLK_EN,
			gpioMatrixSignal: 15,
		}
	case esp.UART2:
		return registerSet{
			cpuInterrupt:     cpuInterruptFromUART2,
			interruptMapReg:  &esp.INTERRUPT_CORE0.CORE_0_INTR_MAP[esp.IRQ_UART2],
			clockReg:         &esp.SYSTEM.PERIP_CLK_EN1,
			resetReg:         &esp.SYSTEM.PERIP_RST_EN1,
			uartClockBitMask: esp.SYSTEM_PERIP_CLK_EN1_UART2_CLK_EN,
			gpioMatrixSignal: 18,
		}
	default:
		return registerSet{}
	}
}

func uartEnableTX(pin Pin) {}
