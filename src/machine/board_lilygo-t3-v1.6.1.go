//go:build lilygo_t3_v1_6_1

// LilyGO T3 V1.6.1 LoRa32 board with an ESP32-PICO-D4, 4 MB flash and an SX1276 or SX1278. Pins are from
// https://github.com/Xinyuan-LilyGO/LilyGo-LoRa-Series/blob/master/schematic/T3_V1.6.1.pdf

package machine

// Header pins. IO34, IO35, IO36 and IO39 are input only. IO19, IO23, IO26, IO32
// and IO33 also go to the LoRa radio. Do not drive IO19, IO26, IO32 or IO33.
const (
	IO0  = GPIO0
	IO2  = GPIO2
	IO4  = GPIO4
	IO12 = GPIO12
	IO13 = GPIO13
	IO14 = GPIO14
	IO15 = GPIO15
	IO19 = GPIO19
	IO21 = GPIO21
	IO22 = GPIO22
	IO23 = GPIO23
	IO25 = GPIO25
	IO26 = GPIO26
	IO32 = GPIO32
	IO33 = GPIO33
	IO34 = GPIO34
	IO35 = GPIO35
	IO36 = GPIO36
	IO39 = GPIO39
)

// Green LED, high is on.
const LED = GPIO25

// Battery voltage through a 100k/100k divider (R42/R43).
const VBAT_SENSE = GPIO35

// UART0 pins, wired to the USB bridge and the header.
const (
	UART_TX_PIN = GPIO1
	UART_RX_PIN = GPIO3
)

// UART2 has no fixed pins. GPIO16 and GPIO17 are used by the ESP32-PICO-D4 flash
// (datasheet table 3). GPIO4 is also DAT1 of the microSD slot, unused in SPI mode.
const (
	UART2_TX_PIN = GPIO4
	UART2_RX_PIN = GPIO34
)

// I2C pins, shared with the SSD1306 OLED.
const (
	SDA_PIN = GPIO21
	SCL_PIN = GPIO22
)

// SPI pins, wired to the LoRa radio.
const (
	SPI_SCK_PIN = GPIO5
	SPI_SDO_PIN = GPIO27
	SPI_SDI_PIN = GPIO19
)

// LoRa radio pins
const (
	LORA_SCK_PIN  = SPI_SCK_PIN
	LORA_SDO_PIN  = SPI_SDO_PIN
	LORA_SDI_PIN  = SPI_SDI_PIN
	LORA_CS_PIN   = GPIO18
	LORA_RST_PIN  = GPIO23
	LORA_DIO0_PIN = GPIO26
	LORA_DIO1_PIN = GPIO33
	LORA_DIO2_PIN = GPIO32
)

// MicroSD pins in SPI mode
const (
	SDCARD_SCK_PIN = GPIO14
	SDCARD_SDO_PIN = GPIO15
	SDCARD_SDI_PIN = GPIO2
	SDCARD_CS_PIN  = GPIO13
)
