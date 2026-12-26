//go:build raspberrypi_3b

package machine

// config.txt needs enable_uart=1 and core_freq=250. The mini UART runs from the
// core clock, which the firmware lowers on under-voltage.

const firmwarePins = true

// The green ACT LED is on the GPIO expander of the firmware and the red PWR LED
// is on its expander line 7. bcm2710-rpi-3-b.dts, leds node.
const (
	LED         = LED_ACT
	LED_ACT Pin = 130
	LED_PWR Pin = 135
)
