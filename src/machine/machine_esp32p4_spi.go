//go:build esp32p4

package machine

import "device/esp"

const spiClockFreq = 40_000_000 // XTAL_CLK, GPSPI2_CLK_SRC_SEL 0. See ESP-IDF hal/esp32p4/include/hal/spi_ll.h spi_ll_set_clk_source.

// GPIO matrix signals for GPSPI2. See ESP-IDF
// components/soc/esp32p4/include/soc/gpio_sig_map.h.
const (
	SPI2_CK_PAD_OUT_IDX = 53
	SPI2_Q_PAD_IN_IDX   = 54
	SPI2_D_PAD_OUT_IDX  = 55
	SPI2_CS_PAD_OUT_IDX = 62
)

// SPI is a general purpose SPI controller on the ESP32-P4.
type SPI struct {
	Bus *esp.SPI2_Type
}

var (
	// SPI0 and SPI1 are used for flash and PSRAM.
	SPI2 = &SPI{esp.SPI2}
)

func spiBusFor(bus *esp.SPI2_Type) (spiBus, bool) {
	switch bus {
	case esp.SPI2:
		return spiBus{
			sckOut: SPI2_CK_PAD_OUT_IDX,
			sdoOut: SPI2_D_PAD_OUT_IDX,
			sdiIn:  SPI2_Q_PAD_IN_IDX,
			csOut:  SPI2_CS_PAD_OUT_IDX,
		}, true
	default:
		return spiBus{}, false
	}
}

// enableSPIClock enables and resets the clock of an SPI bus. The sequence is from
// ESP-IDF esp_hal_gpspi/esp32p4/include/hal/spi_ll.h.
func enableSPIClock(bus *esp.SPI2_Type) {
	switch bus {
	case esp.SPI2:
		esp.HP_SYS_CLKRST.SetSOC_CLK_CTRL1_GPSPI2_SYS_CLK_EN(1)
		esp.HP_SYS_CLKRST.SetSOC_CLK_CTRL2_GPSPI2_APB_CLK_EN(1)
		esp.HP_SYS_CLKRST.SetHP_RST_EN2_RST_EN_SPI2(1)
		esp.HP_SYS_CLKRST.SetHP_RST_EN2_RST_EN_SPI2(0)
		esp.HP_SYS_CLKRST.SetPERI_CLK_CTRL116_GPSPI2_CLK_SRC_SEL(0) // XTAL
		esp.HP_SYS_CLKRST.SetPERI_CLK_CTRL116_GPSPI2_HS_CLK_DIV_NUM(0)
		esp.HP_SYS_CLKRST.SetPERI_CLK_CTRL116_GPSPI2_MST_CLK_DIV_NUM(0)
		esp.HP_SYS_CLKRST.SetPERI_CLK_CTRL116_GPSPI2_HS_CLK_EN(1)
		esp.HP_SYS_CLKRST.SetPERI_CLK_CTRL116_GPSPI2_MST_CLK_EN(1)
	}
}

func (spi *SPI) configure(config SPIConfig, bus spiBus, mode spiMode) error {
	spi.Bus.SLAVE.Set(0)
	spi.Bus.MISC.Set(0)
	spi.Bus.USER.Set(0)
	spi.Bus.USER1.Set(0)
	spi.Bus.SetUSER2_MST_REMPTY_ERR_END_EN(0)
	spi.Bus.CTRL.Set(0)
	spi.Bus.CLK_GATE.Set(0)
	spi.Bus.DMA_CONF.Set(0)
	spi.Bus.SetDMA_CONF_RX_AFIFO_RST(1)
	spi.Bus.SetDMA_CONF_BUF_AFIFO_RST(1)
	spi.Bus.CLOCK.Set(0)

	spi.Bus.SetCLK_GATE_CLK_EN(1)
	spi.Bus.SetCLK_GATE_MST_CLK_SEL(1)
	spi.Bus.SetCLK_GATE_MST_CLK_ACTIVE(1)
	spi.Bus.SetDMA_CONF_SLV_TX_SEG_TRANS_CLR_EN(1)
	spi.Bus.SetDMA_CONF_SLV_RX_SEG_TRANS_CLR_EN(1)
	spi.Bus.SetUSER_USR_MOSI(1)
	spi.Bus.SetUSER_USR_MISO(1)
	spi.Bus.SetUSER_DOUTDIN(1)

	spi.Bus.SetMISC_CK_IDLE_EDGE(mode.idleEdge())
	spi.Bus.SetUSER_CK_OUT_EDGE(mode.outEdge())
	spi.Bus.SetUSER_CS_SETUP(mode.csSetup())

	// Hold CS for one SPI clock after the last edge, as ESP-IDF spi_bus_add_device
	// does by default. A hold time of 0 adds no delay. See spi_ll_master_set_cs_hold.
	spi.Bus.SetUSER_CS_HOLD(1)
	spi.Bus.SetUSER1_CS_HOLD_TIME(1)

	if config.LSBFirst {
		spi.Bus.SetCTRL_WR_BIT_ORDER(1)
		spi.Bus.SetCTRL_RD_BIT_ORDER(1)
	}

	div, _ := freqToClockDiv(config.Frequency)
	spi.Bus.CLOCK.Set(div)

	// Sync config registers so CK_IDLE_EDGE takes effect before CS asserts (ESP32-P4 TRM section 33.4).
	spi.Bus.SetCMD_UPDATE(1)
	for spi.Bus.GetCMD_UPDATE() != 0 {
	}

	return nil
}

func (spi *SPI) start() {
	spi.Bus.SetCMD_UPDATE(1)
	for spi.Bus.GetCMD_UPDATE() != 0 {
	}
	spi.Bus.SetCMD_USR(1)
	for spi.Bus.GetCMD_USR() != 0 {
	}
}

func (spi *SPI) setBitLen(n uint32) {
	spi.Bus.SetMS_DLEN_MS_DATA_BITLEN(n)
}
