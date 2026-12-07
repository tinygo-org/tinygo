//go:build esp32c5 || esp32c6 || esp32h2 || esp32p4

package machine

import (
	"device/esp"
	"runtime/volatile"
)

// uartSync copies the configuration registers into the UART core clock domain.
// See ESP-IDF hal/esp32c6/include/hal/uart_ll.h uart_ll_update.
func uartSync(bus *esp.UART_Type) {
	bus.SetREG_UPDATE(1)
	for bus.GetREG_UPDATE() != 0 {
	}
}

func uartDisableRXFlow(bus *esp.UART_Type) {
	bus.SetHWFC_CONF_RX_FLOW_EN(0)
}

type registerSet struct {
	cpuInterrupt     uint32
	interruptMapReg  *volatile.Register32
	gpioMatrixSignal uint32
}
