//go:build esp32c5 || esp32c6 || esp32h2

package machine

import "device/esp"

func uartPCR(bus *esp.UART_Type) *esp.PCR_UART_Type {
	if bus == esp.UART1 {
		return &esp.PCR.UART[1]
	}
	return &esp.PCR.UART[0]
}

// initUARTClock enables and resets the UART in PCR and selects its clock.
// See ESP-IDF hal/esp32c6/include/hal/uart_ll.h uart_ll_reset_register and uart_ll_set_sclk.
func initUARTClock(bus *esp.UART_Type, regs registerSet) {
	pcr := uartPCR(bus)
	pcr.SetCONF_CLK_EN(1)
	pcr.SetCONF_RST_EN(1)
	pcr.SetCONF_RST_EN(0)
	pcr.SetCLK_CONF_SCLK_SEL(uartSclkSel)
	pcr.SetCLK_CONF_SCLK_EN(1)
	pcr.SetCLK_CONF_SCLK_DIV_NUM(0)
	pcr.SetCLK_CONF_SCLK_DIV_A(0)
	pcr.SetCLK_CONF_SCLK_DIV_B(0)
	for bus.GetREG_UPDATE() != 0 {
	}
}

func (uart *UART) SetBaudRate(baudRate uint32) {
	clk_div, sclk_div := uartDividers(baudRate)
	uart.Bus.SetCLKDIV(clk_div >> 4)
	uart.Bus.SetCLKDIV_FRAG(clk_div & 0xf)
	uartPCR(uart.Bus).SetCLK_CONF_SCLK_DIV_NUM(sclk_div - 1)
}
