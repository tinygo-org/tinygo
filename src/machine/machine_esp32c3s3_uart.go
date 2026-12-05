//go:build esp32c3 || esp32s3

package machine

import "device/esp"

// uartSync does nothing. ESP-IDF does not sync the C3 and S3 configuration registers.
// See ESP-IDF hal/esp32c3/include/hal/uart_ll.h uart_ll_set_data_bit_num.
func uartSync(bus *esp.UART_Type) {}

func uartDisableRXFlow(bus *esp.UART_Type) {
	bus.SetCONF1_RX_FLOW_EN(0)
}
