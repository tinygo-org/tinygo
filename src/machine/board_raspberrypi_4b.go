//go:build raspberrypi_4b

package machine

// config.txt needs enable_uart=1 for the mini UART console.

const firmwarePins = true

// The red PWR LED is active low, on line 2 of the firmware GPIO expander.
// bcm2711-rpi-4-b.dts, led_act and led_pwr nodes.
const (
	LED         = LED_ACT
	LED_ACT Pin = 42
	LED_PWR Pin = 130
)
