//go:build nxp && mk66f18

package machine

import (
	"device/nxp"
	"runtime/volatile"
)

// SPI on the K66, in polled controller mode.
type SPI struct {
	Bus           *nxp.SPI_Type
	SCGC          *volatile.Register32
	SCGCMask      uint32
	SCK, SDO, SDI Pin
}

// SPIConfig is used to store config info for SPI.
type SPIConfig struct {
	Frequency uint32
	SCK       Pin
	SDO       Pin
	SDI       Pin
	LSBFirst  bool
	Mode      uint8
}

var (
	SPI0 = &_SPI0

	_SPI0 = SPI{Bus: nxp.SPI0, SCGC: &nxp.SIM.SCGC6, SCGCMask: nxp.SIM_SCGC6_SPI0, SCK: SPI0_SCK_PIN, SDO: SPI0_SDO_PIN, SDI: SPI0_SDI_PIN}
)

// SPI0 signals are ALT2 on ports A, C, D and E.
// K66 reference manual, Signal Multiplexing chapter, pinout table.
const spiMux = 2

// Prescaler and scaler values for CTAR PBR and BR.
// K66 reference manual, SPI chapter, CTAR register description.
var (
	spiPrescalers = [4]uint8{2, 3, 5, 7}
	spiScalers    = [16]uint16{2, 4, 6, 8, 16, 32, 64, 128, 256, 512, 1024, 2048, 4096, 8192, 16384, 32768}
)

const spiMCR = nxp.SPI_MCR_MSTR

// Configure is intended to setup the SPI interface.
func (spi *SPI) Configure(config SPIConfig) error {
	if config.Frequency == 0 {
		config.Frequency = 4 * MHz
	}
	if config.SCK == 0 && config.SDO == 0 && config.SDI == 0 {
		config.SCK, config.SDO, config.SDI = spi.SCK, spi.SDO, spi.SDI
	}

	spi.SCGC.SetBits(spi.SCGCMask)
	spi.Bus.MCR.Set(spiMCR | nxp.SPI_MCR_HALT | nxp.SPI_MCR_CLR_TXF | nxp.SPI_MCR_CLR_RXF)

	config.SCK.Control().Set(spiMux<<nxp.PORT_PCR0_MUX_Pos | nxp.PORT_PCR0_DSE)
	config.SDO.Control().Set(spiMux<<nxp.PORT_PCR0_MUX_Pos | nxp.PORT_PCR0_DSE)
	config.SDI.Control().Set(spiMux << nxp.PORT_PCR0_MUX_Pos)

	ctar := 7<<nxp.SPI_CTAR_FMSZ_Pos | spiBaud(config.Frequency)
	if config.Mode&2 != 0 {
		ctar |= nxp.SPI_CTAR_CPOL
	}
	if config.Mode&1 != 0 {
		ctar |= nxp.SPI_CTAR_CPHA
	}
	if config.LSBFirst {
		ctar |= nxp.SPI_CTAR_LSBFE
	}
	spi.Bus.CTAR0.Set(ctar)
	spi.Bus.SR.Set(spi.Bus.SR.Get())
	spi.Bus.MCR.Set(spiMCR)
	return nil
}

// spiBaud returns the CTAR baud fields for the highest SCK rate that is not
// higher than freq. DBR is only used with PBR = 2 to keep a 50% duty cycle.
func spiBaud(freq uint32) uint32 {
	best, bestDiv := uint32(len(spiScalers)-1)<<nxp.SPI_CTAR_BR_Pos|3<<nxp.SPI_CTAR_PBR_Pos, uint32(7*32768)
	for p, pbr := range spiPrescalers {
		for b, br := range spiScalers {
			div := uint32(pbr) * uint32(br)
			ctar := uint32(p)<<nxp.SPI_CTAR_PBR_Pos | uint32(b)<<nxp.SPI_CTAR_BR_Pos
			if pbr == 2 && b == 0 {
				div /= 2
				ctar |= nxp.SPI_CTAR_DBR
			}
			if BusFrequency()/div <= freq && div < bestDiv {
				best, bestDiv = ctar, div
			}
		}
	}
	return best
}

// Transfer writes the byte into the register and returns the read content.
func (spi *SPI) Transfer(w byte) (byte, error) {
	spi.Bus.PUSHR.Set(uint32(w))
	for !spi.Bus.SR.HasBits(nxp.SPI_SR_RFDF) {
	}
	r := byte(spi.Bus.POPR.Get())
	spi.Bus.SR.Set(nxp.SPI_SR_RFDF | nxp.SPI_SR_TCF)
	return r, nil
}
