//go:build raspberrypi_2b

package machine

const firmwarePins = false

// The Pi 2B v1.2 has a BCM2837, with the same peripherals and a Cortex-A53
// that runs this Cortex-A7 code.

// The green ACT LED and the red PWR LED of the Raspberry Pi 2 Model B.
const (
	LED         = LED_ACT
	LED_ACT Pin = 47
	LED_PWR Pin = 35
)
