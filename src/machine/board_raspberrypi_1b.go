//go:build raspberrypi_1b

package machine

const firmwarePins = false

// The green ACT LED of the Raspberry Pi 1 Model B is active low. The red PWR
// LED is not on a GPIO. bcm2835-rpi-b-rev2.dts in Linux, leds node.
const (
	LED         = LED_ACT
	LED_ACT Pin = 16
)
