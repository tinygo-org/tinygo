//go:build nrf52

package deepsleep

import (
	"device/nrf"
	"machine"
)

const pinCount = 32

func gpioPort(pin machine.Pin) (*nrf.GPIO_Type, uint32) {
	return nrf.P0, uint32(pin)
}
