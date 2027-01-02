// Hand created file. DO NOT DELETE.
// Definitions that are missing in src/device/rp2/rp2350.go generated from SVDs

//go:build rp2 && rp2350

package rp2

import "runtime/volatile"

// DMA: 12.6.4.1. System DREQ Table from RP2350 Datasheet
// https://datasheets.raspberrypi.com/rp2350/rp2350-datasheet.pdf
const (
	DREQ_PIO0_TX0   = 0
	DREQ_PIO0_TX1   = 1
	DREQ_PIO0_TX2   = 2
	DREQ_PIO0_TX3   = 3
	DREQ_PIO0_RX0   = 4
	DREQ_PIO0_RX1   = 5
	DREQ_PIO0_RX2   = 6
	DREQ_PIO0_RX3   = 7
	DREQ_PIO1_TX0   = 8
	DREQ_PIO1_TX1   = 9
	DREQ_PIO1_TX2   = 10
	DREQ_PIO1_TX3   = 11
	DREQ_PIO1_RX0   = 12
	DREQ_PIO1_RX1   = 13
	DREQ_PIO1_RX2   = 14
	DREQ_PIO1_RX3   = 15
	DREQ_PIO2_TX0   = 16
	DREQ_PIO2_TX1   = 17
	DREQ_PIO2_TX2   = 18
	DREQ_PIO2_TX3   = 19
	DREQ_PIO2_RX0   = 20
	DREQ_PIO2_RX1   = 21
	DREQ_PIO2_RX2   = 22
	DREQ_PIO2_RX3   = 23
	DREQ_SPI0_TX    = 24
	DREQ_SPI0_RX    = 25
	DREQ_SPI1_TX    = 26
	DREQ_SPI1_RX    = 27
	DREQ_UART0_TX   = 28
	DREQ_UART0_RX   = 29
	DREQ_UART1_TX   = 30
	DREQ_UART1_RX   = 31
	DREQ_PWM_WRAP0  = 32
	DREQ_PWM_WRAP1  = 33
	DREQ_PWM_WRAP2  = 34
	DREQ_PWM_WRAP3  = 35
	DREQ_PWM_WRAP4  = 36
	DREQ_PWM_WRAP5  = 37
	DREQ_PWM_WRAP6  = 38
	DREQ_PWM_WRAP7  = 39
	DREQ_PWM_WRAP8  = 40
	DREQ_PWM_WRAP9  = 41
	DREQ_PWM_WRAP10 = 42
	DREQ_PWM_WRAP11 = 43
	DREQ_I2C0_TX    = 44
	DREQ_I2C0_RX    = 45
	DREQ_I2C1_TX    = 46
	DREQ_I2C1_RX    = 47
	DREQ_ADC        = 48
	DREQ_XIP_STREAM = 49
	DREQ_XIP_QMITX  = 50
	DREQ_XIP_QMIRX  = 51
	DREQ_HSTX       = 52
	DREQ_CORESIGHT  = 53
	DREQ_SHA256     = 54
)

// A reset isolates a pad from its function, RP2350 datasheet section 9.7.
const padIsolation = PADS_BANK0_GPIO_ISO

// RESETS_RESET_Msk has the bit of every block in the RESET register.
const RESETS_RESET_Msk = 0x1fffffff

// The SVD names function 9 only as GPCK. It also connects the second QSPI chip select, RP2350 datasheet section 9.4.
const IO_BANK0_GPIO_CTRL_FUNCSEL_XIP_CS1 = 9

// Writes to most POWMAN registers need this in the upper half, RP2350 datasheet section 6.4.
const powmanPassword = 0x5AFE_0000

// POWMANWrite sets the lower 16 bits of a POWMAN register.
func POWMANWrite(reg *volatile.Register32, v uint32) {
	reg.Set(powmanPassword | v&0xFFFF)
}

// POWMANSet sets bits in a POWMAN register with one write.
func POWMANSet(reg *volatile.Register32, bits uint32) {
	AtomicSet(reg, powmanPassword|bits)
}

// POWMANClear clears bits in a POWMAN register with one write.
func POWMANClear(reg *volatile.Register32, bits uint32) {
	AtomicClear(reg, powmanPassword|bits)
}
