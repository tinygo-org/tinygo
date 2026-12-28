//go:build ch32v003

package machine

import "device/ch32"

const deviceName = ch32.Device

func CPUFrequency() uint32 {
	return 48 * MHz
}

const (
	PA1 Pin = 1
	PA2 Pin = 2

	PC0 Pin = 16 + 0
	PC1 Pin = 16 + 1
	PC2 Pin = 16 + 2
	PC3 Pin = 16 + 3
	PC4 Pin = 16 + 4
	PC5 Pin = 16 + 5
	PC6 Pin = 16 + 6
	PC7 Pin = 16 + 7

	PD0 Pin = 24 + 0
	PD1 Pin = 24 + 1
	PD2 Pin = 24 + 2
	PD3 Pin = 24 + 3
	PD4 Pin = 24 + 4
	PD5 Pin = 24 + 5
	PD6 Pin = 24 + 6
	PD7 Pin = 24 + 7
)

// The low 4 bits are the CNF and MODE fields of the pin in GPIOx_CFGLR.
const (
	PinInputAnalog     PinMode = 0b0000
	PinInput           PinMode = 0b0100
	PinInputPulldown   PinMode = 0b1000
	PinInputPullup     PinMode = 0b1000 | pinPullup
	PinOutput          PinMode = 0b0001
	PinOutputOpenDrain PinMode = 0b0101

	pinPullup = 1 << 4
)

func (p Pin) getPortPin() (port *ch32.GPIO_Type, pin uint8) {
	switch {
	case p >= PD0:
		port = ch32.GPIOD
	case p >= PC0:
		port = ch32.GPIOC
	default:
		port = ch32.GPIOA
	}
	return port, uint8(p) % 8
}

// Configure this pin with the given configuration.
func (p Pin) Configure(config PinConfig) {
	port, pin := p.getPortPin()
	switch config.Mode {
	case PinInputPullup, PinInputPulldown:
		// The output data register selects the pull direction.
		p.Set(config.Mode == PinInputPullup)
	}
	port.CFGLR.ReplaceBits(uint32(config.Mode)&0b1111, 0b1111, pin*4)
}

// Set the pin to high or low.
func (p Pin) Set(high bool) {
	port, pin := p.getPortPin()
	if high {
		port.BSHR.Set(1 << pin)
	} else {
		port.BCR.Set(1 << pin)
	}
}

// Get returns the current value of a GPIO pin.
func (p Pin) Get() bool {
	port, pin := p.getPortPin()
	return port.INDR.HasBits(1 << pin)
}
