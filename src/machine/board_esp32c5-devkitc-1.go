//go:build esp32c5_devkitc_1

// This file contains the pin mappings for the Espressif ESP32-C5-DevKitC-1 board.
//
// - https://docs.espressif.com/projects/esp-dev-kits/en/latest/esp32c5/esp32-c5-devkitc-1/user_guide.html
// - https://github.com/espressif/arduino-esp32/blob/master/variants/esp32c5/pins_arduino.h

package machine

// Data pin of the onboard addressable RGB LED. The board has no plain LED.
const (
	WS2812   = GPIO27
	NEOPIXEL = WS2812
)

// BOOT button
const (
	BUTTON = GPIO28
)

// Analog pins
const (
	A0 = GPIO1
	A1 = GPIO2
	A2 = GPIO3
	A3 = GPIO4
	A4 = GPIO5
	A5 = GPIO6
)

// UART pins, connected to the USB-to-UART bridge
const (
	UART0_TX_PIN = GPIO11
	UART0_RX_PIN = GPIO12
	UART_TX_PIN  = UART0_TX_PIN
	UART_RX_PIN  = UART0_RX_PIN
)

// I2C pins
const (
	SDA_PIN = GPIO0
	SCL_PIN = GPIO1
)

// SPI pins
const (
	SPI_SCK_PIN = GPIO10
	SPI_SDI_PIN = GPIO9
	SPI_SDO_PIN = GPIO8
	SPI_CS_PIN  = GPIO6
)
