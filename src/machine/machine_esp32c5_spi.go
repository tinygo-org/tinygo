//go:build esp32c5

package machine

import "device/esp"

// PLL_F160M divided by 2, PCR SPI2_CLKM_SEL 1. See ESP-IDF hal/esp32c5/include/hal/spi_ll.h spi_ll_set_clk_source.
const spiClockFreq = 80_000_000

// GPIO matrix signals, from ESP-IDF soc/esp32c5/include/soc/gpio_sig_map.h.
const (
	FSPICLK_IN_IDX  = uint32(56)
	FSPICLK_OUT_IDX = uint32(56)
	FSPIQ_IN_IDX    = uint32(57)
	FSPIQ_OUT_IDX   = uint32(57)
	FSPID_IN_IDX    = uint32(58)
	FSPID_OUT_IDX   = uint32(58)
	FSPIHD_IN_IDX   = uint32(59)
	FSPIHD_OUT_IDX  = uint32(59)
	FSPIWP_IN_IDX   = uint32(60)
	FSPIWP_OUT_IDX  = uint32(60)
	FSPICS0_IN_IDX  = uint32(61)
	FSPICS0_OUT_IDX = uint32(61)
	FSPICS1_OUT_IDX = uint32(101)
	FSPICS2_OUT_IDX = uint32(102)
	FSPICS3_OUT_IDX = uint32(103)
	FSPICS4_OUT_IDX = uint32(104)
	FSPICS5_OUT_IDX = uint32(105)
)

// enableSPIClock enables and resets the clock of an SPI bus.
func enableSPIClock(bus *esp.SPI2_Type) {
	switch bus {
	case esp.SPI2:
		esp.PCR.SetSPI2_CONF_SPI2_CLK_EN(1)
		esp.PCR.SetSPI2_CONF_SPI2_RST_EN(1)
		esp.PCR.SetSPI2_CONF_SPI2_RST_EN(0)
		esp.PCR.SetSPI2_CLKM_CONF_SPI2_CLKM_SEL(1)
		esp.PCR.SetSPI2_CLKM_CONF_SPI2_CLKM_DIV_NUM(1)
		esp.PCR.SetSPI2_CLKM_CONF_SPI2_CLKM_EN(1)
	}
}
