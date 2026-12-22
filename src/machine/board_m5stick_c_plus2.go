//go:build m5stick_c_plus2

// Pin mapping for the M5Stack M5StickC Plus2 (ESP32-PICO-V3-02).
// doc: https://docs.m5stack.com/en/core/StickC-Plus2
// The memory pins GPIO6, GPIO9, GPIO10, GPIO11, GPIO16, GPIO17, GPIO18 and GPIO23
// are connected inside the package and are not defined here.

package machine

const (
	IO0  = GPIO0  // MIC_CLK
	IO1  = GPIO1  // U0TXD
	IO2  = GPIO2  // BUZZER
	IO3  = GPIO3  // U0RXD
	IO4  = GPIO4  // POWER_HOLD
	IO5  = GPIO5  // LCD_CS
	IO12 = GPIO12 // LCD_RST
	IO13 = GPIO13 // LCD_SCK
	IO14 = GPIO14 // LCD_DC
	IO15 = GPIO15 // LCD_MOSI
	IO19 = GPIO19 // IR / LED
	IO21 = GPIO21 // SDA0
	IO22 = GPIO22 // SCL0
	IO25 = GPIO25 // HAT
	IO26 = GPIO26 // HAT
	IO27 = GPIO27 // LCD_BL
	IO32 = GPIO32 // SDA1 / TX
	IO33 = GPIO33 // SCL1 / RX
	IO34 = GPIO34 // MIC_DATA
	IO35 = GPIO35 // BUTTON_C
	IO36 = GPIO36 // HAT ADC
	IO37 = GPIO37 // BUTTON_A
	IO38 = GPIO38 // BATTERY_ADC
	IO39 = GPIO39 // BUTTON_B
)

const (
	// Buttons
	BUTTON_A = IO37
	BUTTON_B = IO39
	BUTTON_C = IO35
	BUTTON   = BUTTON_A

	// Buzzer and power hold
	BUZZER     = IO2
	POWER_HOLD = IO4
	IR         = IO19
	LED        = IO19
)

// SPI pins
const (
	SPI0_SCK_PIN = IO13
	SPI0_SDO_PIN = IO15
	SPI0_CS0_PIN = IO5

	// LCD (ST7789V2)
	LCD_SCK_PIN = SPI0_SCK_PIN
	LCD_SDO_PIN = SPI0_SDO_PIN
	LCD_SS_PIN  = SPI0_CS0_PIN
	LCD_DC_PIN  = IO14
	LCD_RST_PIN = IO12
	LCD_BL_PIN  = IO27
)

// I2C pins
const (
	// Internal I2C (BM8563 / MPU6886)
	SDA0_PIN = IO21
	SCL0_PIN = IO22

	// External I2C (Grove port)
	SDA1_PIN = IO32
	SCL1_PIN = IO33

	SDA_PIN = SDA1_PIN
	SCL_PIN = SCL1_PIN
)

// ADC pins
const (
	ADC1 Pin = IO36

	BATTERY_ADC_PIN = IO38
)

// DAC pins
const (
	DAC1 Pin = IO25
	DAC2 Pin = IO26
)

// UART pins
const (
	// UART0 (CH9102 USB serial)
	UART0_TX_PIN = IO1
	UART0_RX_PIN = IO3

	UART_TX_PIN = UART0_TX_PIN
	UART_RX_PIN = UART0_RX_PIN

	// Grove port
	UART2_TX_PIN = IO32
	UART2_RX_PIN = IO33
)
