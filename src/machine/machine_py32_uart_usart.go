//go:build py32 && !py32_uart_type && !py32_usart_unnumbered && machine.uart

package machine

import "device/py32"

func defaultUSART() *py32.USART_Type {
	return py32.USART1
}
