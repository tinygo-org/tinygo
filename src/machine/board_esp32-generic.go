//go:build esp32_generic

package machine

// I2C pins
const (
	SDA_PIN = NoPin
	SCL_PIN = NoPin
)

// UART2 pins. These match the ESP32 default UART2 mapping.
const (
	UART2_TX_PIN = GPIO17
	UART2_RX_PIN = GPIO16
)
