//go:build raspberrypi_zero_w

package machine

const firmwarePins = false

// The green ACT LED of the Raspberry Pi Zero W is active low.
// bcm2835-rpi-zero-w.dts in Linux, leds node.
const (
	LED         = LED_ACT
	LED_ACT Pin = 47
)
