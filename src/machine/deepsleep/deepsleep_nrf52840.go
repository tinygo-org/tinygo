//go:build nrf52833 || nrf52840

package deepsleep

import (
	"device/nrf"
	"machine"
)

const pinCount = 48

func gpioPort(pin machine.Pin) (*nrf.GPIO_Type, uint32) {
	if pin >= 32 {
		return nrf.P1, uint32(pin - 32)
	}
	return nrf.P0, uint32(pin)
}
