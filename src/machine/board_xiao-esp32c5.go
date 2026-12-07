//go:build xiao_esp32c5

// This file contains the pin mappings for the Seeed XIAO ESP32C5 board.
//
// Seeed Studio XIAO ESP32C5 is an IoT mini development board based on
// the Espressif ESP32-C5 dual band WiFi 6 / Bluetooth 5 / 802.15.4 chip.
//
// - https://wiki.seeedstudio.com/xiao_esp32c5_getting_started/

package machine

// Digital Pins
const (
	D0  = GPIO1
	D1  = GPIO0
	D2  = GPIO25
	D3  = GPIO7
	D4  = GPIO23
	D5  = GPIO24
	D6  = GPIO11
	D7  = GPIO12
	D8  = GPIO8
	D9  = GPIO9
	D10 = GPIO10
)

// Analog pins
const (
	A0 = GPIO1
	A1 = GPIO2
	A2 = GPIO3
	A3 = GPIO4
	A4 = GPIO5
)

// UART pins
const (
	UART0_TX_PIN = GPIO11
	UART0_RX_PIN = GPIO12
	UART_TX_PIN  = UART0_TX_PIN
	UART_RX_PIN  = UART0_RX_PIN
)

// I2C pins
const (
	SDA_PIN = GPIO23
	SCL_PIN = GPIO24
)

// SPI pins
const (
	SPI_SCK_PIN = GPIO8
	SPI_SDI_PIN = GPIO9
	SPI_SDO_PIN = GPIO10
)

// Onboard LED and button
const (
	LED    = GPIO27
	BUTTON = GPIO28
)
