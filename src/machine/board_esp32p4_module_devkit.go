//go:build esp32p4_module_devkit

package machine

// Pins for the Waveshare ESP32-P4-Module-DEV-KIT.
// https://docs.waveshare.com/ESP32-P4-Module-DEV-KIT
const (
	UART0_TX_PIN = GPIO37
	UART0_RX_PIN = GPIO38
	UART_TX_PIN  = UART0_TX_PIN
	UART_RX_PIN  = UART0_RX_PIN

	SDA_PIN = GPIO7
	SCL_PIN = GPIO8
)

// I2S0 pins for the on-board ES8311 codec.
const (
	I2S_MCLK  = GPIO13
	I2S_BCLK  = GPIO12
	I2S_LRCLK = GPIO10
	I2S_SDATA = GPIO9
	I2S_DIN   = GPIO11
	AMP_EN    = GPIO53
)

const AMP_EN_ACTIVE_HIGH = true
