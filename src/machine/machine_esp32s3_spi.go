//go:build esp32s3

package machine

// ESP32-S3 SPI support based on ESP-IDF HAL
// Simple but correct implementation following spi_ll.h
// SPI0 = hardware SPI2 (FSPI), SPI1 = hardware SPI3 (HSPI)
// https://docs.espressif.com/projects/esp-idf/en/latest/esp32s3/api-reference/peripherals/spi_master.html

import "device/esp"

const (
	// APB_CLK, MST_CLK_SEL 1. See ESP-IDF hal/esp32s3/include/hal/spi_ll.h spi_ll_master_cal_clock.
	spiClockFreq = 80_000_000

	// Default SPI frequency - maximum safe speed
	SPI_DEFAULT_FREQUENCY = 80_000_000 // 80MHz
)

// ESP32-S3 GPIO Matrix signal indices for SPI - CORRECTED from ESP-IDF gpio_sig_map.h
const (
	// SPI2 (FSPI) signals - Hardware SPI2 - CORRECT VALUES from ESP-IDF
	SPI2_CLK_OUT_IDX = uint32(101) // FSPICLK_OUT_IDX
	SPI2_CLK_IN_IDX  = uint32(101) // FSPICLK_IN_IDX
	SPI2_Q_OUT_IDX   = uint32(102) // FSPIQ_OUT_IDX (MISO)
	SPI2_Q_IN_IDX    = uint32(102) // FSPIQ_IN_IDX
	SPI2_D_OUT_IDX   = uint32(103) // FSPID_OUT_IDX (MOSI)
	SPI2_D_IN_IDX    = uint32(103) // FSPID_IN_IDX
	SPI2_CS0_OUT_IDX = uint32(110) // FSPICS0_OUT_IDX

	// SPI3 (HSPI) signals - Hardware SPI3 - CORRECTED from ESP-IDF gpio_sig_map.h
	// Source: /esp-idf/components/soc/esp32s3/include/soc/gpio_sig_map.h
	SPI3_CLK_OUT_IDX = uint32(66) // Line 136: SPI3_CLK_OUT_IDX
	SPI3_CLK_IN_IDX  = uint32(66) // Line 135: SPI3_CLK_IN_IDX
	SPI3_Q_OUT_IDX   = uint32(67) // Line 138: SPI3_Q_OUT_IDX (MISO)
	SPI3_Q_IN_IDX    = uint32(67) // Line 137: SPI3_Q_IN_IDX
	SPI3_D_OUT_IDX   = uint32(68) // Line 140: SPI3_D_OUT_IDX (MOSI)
	SPI3_D_IN_IDX    = uint32(68) // Line 139: SPI3_D_IN_IDX
	SPI3_CS0_OUT_IDX = uint32(71) // Line 146: SPI3_CS0_OUT_IDX
)

type SPI struct {
	Bus *esp.SPI2_Type
}

var (
	SPI0 = &SPI{esp.SPI2} // Primary SPI (FSPI)
	SPI1 = &SPI{esp.SPI3} // Secondary SPI (HSPI)
)

func spiBusFor(bus *esp.SPI2_Type) (spiBus, bool) {
	switch bus {
	case esp.SPI2:
		return spiBus{
			sckOut: SPI2_CLK_OUT_IDX,
			sdoOut: SPI2_D_OUT_IDX,
			sdiIn:  SPI2_Q_IN_IDX,
			csOut:  SPI2_CS0_OUT_IDX,
		}, true
	case esp.SPI3:
		return spiBus{
			sckOut: SPI3_CLK_OUT_IDX,
			sdoOut: SPI3_D_OUT_IDX,
			sdiIn:  SPI3_Q_IN_IDX,
			csOut:  SPI3_CS0_OUT_IDX,
		}, true
	default:
		return spiBus{}, false
	}
}

// enableSPIClock enables and resets the clock of an SPI bus.
func enableSPIClock(bus *esp.SPI2_Type) {
	switch bus {
	case esp.SPI2:
		esp.SYSTEM.SetPERIP_CLK_EN0_SPI2_CLK_EN(1)
		esp.SYSTEM.SetPERIP_RST_EN0_SPI2_RST(1)
		esp.SYSTEM.SetPERIP_RST_EN0_SPI2_RST(0)
	case esp.SPI3:
		esp.SYSTEM.SetPERIP_CLK_EN0_SPI3_CLK_EN(1)
		esp.SYSTEM.SetPERIP_RST_EN0_SPI3_RST(1)
		esp.SYSTEM.SetPERIP_RST_EN0_SPI3_RST(0)
	}
}

func (spi *SPI) configure(config SPIConfig, bus spiBus, mode spiMode) error {
	// Reset timing: cs_setup_time = 0, cs_hold_time = 0
	spi.Bus.USER1.Set(0)

	// Use all 64 bytes of the buffer
	spi.Bus.SetUSER_USR_MISO_HIGHPART(0)
	spi.Bus.SetUSER_USR_MOSI_HIGHPART(0)

	// Disable unneeded interrupts and clear all USER bits first
	spi.Bus.SLAVE.Set(0)
	spi.Bus.USER.Set(0)

	spi.Bus.MISC.Set(0)
	spi.Bus.CTRL.Set(0)
	spi.Bus.CLOCK.Set(0)

	spi.Bus.W[0].Set(0)
	spi.Bus.W[1].Set(0)
	spi.Bus.W[2].Set(0)
	spi.Bus.W[3].Set(0)

	spi.Bus.SetCLK_GATE_CLK_EN(1)
	spi.Bus.SetCLK_GATE_MST_CLK_ACTIVE(1)
	spi.Bus.SetCLK_GATE_MST_CLK_SEL(1)

	spi.Bus.DMA_CONF.Set(0)
	spi.Bus.SetDMA_CONF_SLV_TX_SEG_TRANS_CLR_EN(1)
	spi.Bus.SetDMA_CONF_SLV_RX_SEG_TRANS_CLR_EN(1)

	spi.Bus.SetUSER_USR_MOSI(1)
	spi.Bus.SetUSER_USR_MISO(1)
	spi.Bus.SetUSER_DOUTDIN(1)
	spi.Bus.SetCTRL_WR_BIT_ORDER(0) // MSB first
	spi.Bus.SetCTRL_RD_BIT_ORDER(0) // MSB first

	spi.Bus.SetMISC_CK_DIS(0) // enable the CLK output

	spi.Bus.SetMISC_CK_IDLE_EDGE(mode.idleEdge())
	spi.Bus.SetUSER_CK_OUT_EDGE(mode.outEdge())

	// Hold CS for one SPI clock after the last edge, as ESP-IDF spi_bus_add_device
	// does by default. A hold time of 0 adds no delay. See spi_ll_master_set_cs_hold.
	spi.Bus.SetUSER_CS_HOLD(1)
	spi.Bus.SetUSER1_CS_HOLD_TIME(1)

	div, _ := freqToClockDiv(config.Frequency)
	spi.Bus.CLOCK.Set(div)

	// Sync config registers so CK_IDLE_EDGE takes effect before CS asserts (ESP32-S3 TRM section 29.4).
	spi.Bus.SetCMD_UPDATE(1)
	for spi.Bus.GetCMD_UPDATE() != 0 {
	}

	return nil
}
