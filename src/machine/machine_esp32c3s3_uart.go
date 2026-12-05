//go:build esp32c3 || esp32s3

package machine

import (
	"device/esp"
	"runtime/volatile"
)

// uartSync does nothing. ESP-IDF does not sync the C3 and S3 configuration registers.
// See ESP-IDF hal/esp32c3/include/hal/uart_ll.h uart_ll_set_data_bit_num.
func uartSync(bus *esp.UART_Type) {}

func uartDisableRXFlow(bus *esp.UART_Type) {
	bus.SetCONF1_RX_FLOW_EN(0)
}

type registerSet struct {
	cpuInterrupt     uint32
	interruptMapReg  *volatile.Register32
	clockReg         *volatile.Register32
	resetReg         *volatile.Register32
	uartClockBitMask uint32
	gpioMatrixSignal uint32
}

// initUARTClock enables and resets the UART and selects APB_CLK.
// See ESP-IDF hal/esp32c3/include/hal/uart_ll.h uart_ll_reset_register.
func initUARTClock(bus *esp.UART_Type, regs registerSet) {
	esp.SYSTEM.PERIP_CLK_EN0.SetBits(esp.SYSTEM_PERIP_CLK_EN0_UART_MEM_CLK_EN)
	regs.clockReg.SetBits(regs.uartClockBitMask)
	regs.resetReg.ClearBits(regs.uartClockBitMask)
	bus.SetCLK_CONF_RST_CORE(1)
	regs.resetReg.SetBits(regs.uartClockBitMask)
	regs.resetReg.ClearBits(regs.uartClockBitMask)
	bus.SetCLK_CONF_RST_CORE(0)
	bus.SetCLK_CONF_SCLK_SEL(1)
	bus.SetCLK_CONF_SCLK_DIV_NUM(0)
	bus.SetCLK_CONF_SCLK_DIV_A(0)
	bus.SetCLK_CONF_SCLK_DIV_B(0)
}

func (uart *UART) SetBaudRate(baudRate uint32) {
	clk_div, sclk_div := uartDividers(baudRate)
	uart.Bus.SetCLKDIV(clk_div >> 4)
	uart.Bus.SetCLKDIV_FRAG(clk_div & 0xf)
	uart.Bus.SetCLK_CONF_SCLK_DIV_NUM(sclk_div - 1)
}
