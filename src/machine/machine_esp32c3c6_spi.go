//go:build esp32c3 || esp32c5 || esp32c6

package machine

// SPI2 is the general purpose SPI controller on the ESP32-C3 and ESP32-C6. SPI0
// and SPI1 access the attached flash memory. Both chips have the same SPI2
// registers, so this code serves both.

import (
	"device/esp"
	"runtime/volatile"
	"unsafe"
)

// Serial Peripheral Interface on the ESP32-C3 and ESP32-C6.
type SPI struct {
	Bus *esp.SPI2_Type
}

var (
	// SPI0 and SPI1 are reserved for use by the caching system etc.
	SPI2 = &SPI{esp.SPI2}
	SPI0 = SPI2
)

func spiBusFor(bus *esp.SPI2_Type) (spiBus, bool) {
	switch bus {
	case esp.SPI2:
		return spiBus{
			sckOut: FSPICLK_OUT_IDX,
			sdoOut: FSPID_OUT_IDX,
			sdiIn:  FSPIQ_IN_IDX,
			csOut:  FSPICS0_OUT_IDX,
		}, true
	default:
		return spiBus{}, false
	}
}

func (spi *SPI) configure(config SPIConfig, bus spiBus, mode spiMode) error {
	// init the spi2 bus
	spi.Bus.SLAVE.Set(0)
	spi.Bus.MISC.Set(0)
	spi.Bus.USER.Set(0)
	spi.Bus.USER1.Set(0)
	spi.Bus.CTRL.Set(0)
	spi.Bus.CLK_GATE.Set(0)
	spi.Bus.DMA_CONF.Set(0)
	spi.Bus.SetDMA_CONF_RX_AFIFO_RST(1)
	spi.Bus.SetDMA_CONF_BUF_AFIFO_RST(1)
	spi.Bus.CLOCK.Set(0)

	// clear data buf
	spi.Bus.W[0].Set(0)
	spi.Bus.W[1].Set(0)
	spi.Bus.W[2].Set(0)
	spi.Bus.W[3].Set(0)
	spi.Bus.W[4].Set(0)
	spi.Bus.W[5].Set(0)
	spi.Bus.W[6].Set(0)
	spi.Bus.W[7].Set(0)
	spi.Bus.W[8].Set(0)
	spi.Bus.W[9].Set(0)
	spi.Bus.W[10].Set(0)
	spi.Bus.W[11].Set(0)
	spi.Bus.W[12].Set(0)
	spi.Bus.W[13].Set(0)
	spi.Bus.W[14].Set(0)
	spi.Bus.W[15].Set(0)

	// start the spi2 bus
	spi.Bus.SetCLK_GATE_CLK_EN(1)
	spi.Bus.SetCLK_GATE_MST_CLK_SEL(1)
	spi.Bus.SetCLK_GATE_MST_CLK_ACTIVE(1)
	spi.Bus.SetDMA_CONF_SLV_TX_SEG_TRANS_CLR_EN(1)
	spi.Bus.SetDMA_CONF_SLV_RX_SEG_TRANS_CLR_EN(1)
	spi.Bus.SetDMA_CONF_DMA_SLV_SEG_TRANS_EN(0)
	spi.Bus.SetUSER_USR_MOSI(1)
	spi.Bus.SetUSER_USR_MISO(1)
	spi.Bus.SetUSER_DOUTDIN(1)

	// set spi2 data mode
	spi.Bus.SetMISC_CK_IDLE_EDGE(mode.idleEdge())
	spi.Bus.SetUSER_CK_OUT_EDGE(mode.outEdge())
	spi.Bus.SetUSER_CS_SETUP(mode.csSetup())

	// CTRL is clear, so the bit order is MSB first unless LSBFirst is set.
	if config.LSBFirst {
		spi.Bus.SetCTRL_WR_BIT_ORDER(1)
		spi.Bus.SetCTRL_RD_BIT_ORDER(1)
	}

	// configure SPI bus clock
	spi.Bus.CLOCK.Set(freqToClockDiv(config.Frequency))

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

func (spi *SPI) buffer() *[16]volatile.Register32 {
	return (*[16]volatile.Register32)(unsafe.Pointer(&spi.Bus.W[0]))
}
