//go:build arduino_uno_r4_wifi

// Pin definitions are derived from ArduinoCore-renesas 1.6.0 sources:
//
// - variants/UNOWIFIR4/variant.cpp
// - variants/UNOWIFIR4/pinmux.inc
//
// Flashing requires the Arduino fork of bossac, found in PATH as "bossac".
// See https://github.com/arduino/BOSSA

package machine

const (
	D0  Pin = P3_01
	D1  Pin = P3_02
	D2  Pin = P1_04
	D3  Pin = P1_05
	D4  Pin = P1_06
	D5  Pin = P1_07
	D6  Pin = P1_11
	D7  Pin = P1_12
	D8  Pin = P3_04
	D9  Pin = P3_03
	D10 Pin = P1_03
	D11 Pin = P4_11
	D12 Pin = P4_10
	D13 Pin = P1_02

	D14 Pin = A0
	D15 Pin = A1
	D22 Pin = P1_09
	D23 Pin = P1_10
	D24 Pin = P5_01
	D25 Pin = P5_02
	D26 Pin = P4_00
	D27 Pin = P4_01
)

const (
	A0 Pin = P0_14
	A1 Pin = P0_00
	A2 Pin = P0_01
	A3 Pin = P0_02
	A4 Pin = P1_01
	A5 Pin = P1_00
)

const (
	ADC0 Pin = A0
	ADC1 Pin = A1
	ADC2 Pin = A2
	ADC3 Pin = A3
	ADC4 Pin = A4
	ADC5 Pin = A5
)

const (
	PWM_D3_PIN  Pin = D3
	PWM_D5_PIN  Pin = D5
	PWM_D6_PIN  Pin = D6
	PWM_D9_PIN  Pin = D9
	PWM_D10_PIN Pin = D10
	PWM_D11_PIN Pin = D11
)

const LED = D13

const (
	UART_TX_PIN Pin = UART1_TX_PIN
	UART_RX_PIN Pin = UART1_RX_PIN

	UART1_TX_PIN Pin = D22
	UART1_RX_PIN Pin = D23
	UART2_TX_PIN Pin = D1
	UART2_RX_PIN Pin = D0
	UART3_TX_PIN Pin = D24
	UART3_RX_PIN Pin = D25
)

const (
	SDA_PIN Pin = A4
	SCL_PIN Pin = A5

	SDA1_PIN Pin = D27
	SCL1_PIN Pin = D26

	I2C0_SDA_PIN Pin = SDA_PIN
	I2C0_SCL_PIN Pin = SCL_PIN
	I2C1_SDA_PIN Pin = SDA1_PIN
	I2C1_SCL_PIN Pin = SCL1_PIN
)

const (
	SPI_SDO_PIN Pin = D11
	SPI_SDI_PIN Pin = D12
	SPI_SCK_PIN Pin = D13
	SPI_CS_PIN  Pin = D10

	SPI0_SDO_PIN Pin = SPI_SDO_PIN
	SPI0_SDI_PIN Pin = SPI_SDI_PIN
	SPI0_SCK_PIN Pin = SPI_SCK_PIN
)

const (
	CAN_TX_PIN Pin = D10
	CAN_RX_PIN Pin = D13
)

const DAC0_PIN Pin = A0

const AVCC_MEASURE_PIN Pin = P5_00

const (
	ADC_CH0_PIN  Pin = A1
	ADC_CH1_PIN  Pin = A2
	ADC_CH2_PIN  Pin = A3
	ADC_CH9_PIN  Pin = A0
	ADC_CH16_PIN Pin = AVCC_MEASURE_PIN
	ADC_CH17_PIN Pin = D24
	ADC_CH18_PIN Pin = D25
	ADC_CH19_PIN Pin = D10
	ADC_CH20_PIN Pin = D13
	ADC_CH21_PIN Pin = A4
	ADC_CH22_PIN Pin = A5
)

// UART1 connects to the ESP32-S3, which bridges it to the USB CDC port.
// UART2 is on the D0/D1 header pins.
// UART3 connects to the ESP32-S3 AT command interface (SerialNina in the
// Arduino core).
var (
	UART1       = &sci9UART
	UART2       = &sci2UART
	UART3       = &sci1UART
	DefaultUART = UART1
)

// SPI0 is on the D11 to D13 header pins.
var SPI0 = &spi0

// I2C0 is on the A4/A5 header pins (hardware IIC1).
// I2C1 is on the Qwiic connector (hardware IIC0).
var (
	I2C0 = &iic1
	I2C1 = &iic0
)

func init() {
	UART1.txPin, UART1.rxPin = UART1_TX_PIN, UART1_RX_PIN
	UART2.txPin, UART2.rxPin = UART2_TX_PIN, UART2_RX_PIN
	UART3.txPin, UART3.rxPin = UART3_TX_PIN, UART3_RX_PIN
	SPI0.sckPin, SPI0.sdoPin, SPI0.sdiPin = SPI0_SCK_PIN, SPI0_SDO_PIN, SPI0_SDI_PIN
	I2C0.sdaPin, I2C0.sclPin = I2C0_SDA_PIN, I2C0_SCL_PIN
	I2C1.sdaPin, I2C1.sclPin = I2C1_SDA_PIN, I2C1_SCL_PIN
}
