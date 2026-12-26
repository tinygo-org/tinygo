//go:build ra4m1

package machine

import (
	"device/renesas"
	"errors"
	"runtime/volatile"
	"unsafe"
)

// SPI modules run from PCLKA, set to 48 MHz in runtime_ra4m1.go.
const spiClockFrequency = 48_000_000

// PSEL value for the SPI pin function (R01UH0887 tables 19.6 to 19.13).
const pselSPI uint32 = 0x06

// SPDCR.SPBYT selects byte access to SPDR. It is missing from the SVD.
// See ArduinoCore-renesas 1.6.0 libraries/SPI/SPI.cpp configSpi.
const spiSPDCR_SPBYT = 0x40

// RSPCK must not exceed 16 MHz (R01UH0887 table 48.36 note 4), so the
// fastest setting at 48 MHz PCLKA is 12 MHz.
const spiMaxFrequency = 12_000_000

var errSPIFrequencyTooLow = errors.New("spi: frequency too low")

// SPIConfig is used to configure the SPI bus.
type SPIConfig struct {
	Frequency uint32
	SCK       Pin
	SDO       Pin
	SDI       Pin
	LSBFirst  bool
	Mode      uint8
}

// SPI is a RSPI module in master mode. Chip select is a GPIO pin handled by
// the caller.
type SPI struct {
	Bus      *renesas.SPI0_Type
	mstpMask uint32
	index    uint8
	sckPin   Pin
	sdoPin   Pin
	sdiPin   Pin
}

var (
	spi0 = SPI{
		Bus:      renesas.SPI0,
		mstpMask: renesas.MSTP_MSTPCRB_MSTPB19_Msk,
		index:    0,
	}
	spi1 = SPI{
		Bus:      (*renesas.SPI0_Type)(unsafe.Pointer(renesas.SPI1)),
		mstpMask: renesas.MSTP_MSTPCRB_MSTPB18_Msk,
		index:    1,
	}
)

// spiSCKPin, spiSDOPin and spiSDIPin report whether p can carry that signal
// for the given SPI module. See ArduinoCore-renesas 1.6.0
// variants/UNOWIFIR4/pinmux.inc.
func spiSCKPin(index uint8, p Pin) bool {
	switch index {
	case 0:
		return p == P1_02
	case 1:
		return p == P1_11 || p == P2_04
	}
	return false
}

func spiSDOPin(index uint8, p Pin) bool {
	switch index {
	case 0:
		return p == P4_11 || p == P1_01
	case 1:
		return p == P1_09
	}
	return false
}

func spiSDIPin(index uint8, p Pin) bool {
	switch index {
	case 0:
		return p == P4_10 || p == P1_00
	case 1:
		return p == P1_10
	}
	return false
}

// Configure the SPI bus. SDO or SDI may be NoPin for a one way bus.
func (spi *SPI) Configure(config SPIConfig) error {
	if config.SCK == 0 {
		config.SCK = spi.sckPin
	}
	if config.SDO == 0 {
		config.SDO = spi.sdoPin
	}
	if config.SDI == 0 {
		config.SDI = spi.sdiPin
	}
	if config.Frequency == 0 {
		config.Frequency = 4_000_000
	}

	if !spiSCKPin(spi.index, config.SCK) {
		return ErrInvalidClockPin
	}
	if config.SDO != NoPin && !spiSDOPin(spi.index, config.SDO) {
		return ErrInvalidOutputPin
	}
	if config.SDI != NoPin && !spiSDIPin(spi.index, config.SDI) {
		return ErrInvalidInputPin
	}

	spbr, brdv, ok := spiBitRate(config.Frequency)
	if !ok {
		return errSPIFrequencyTooLow
	}

	// Init sequence from ArduinoCore-renesas 1.6.0 libraries/SPI/SPI.cpp
	// configSpi and R01UH0887 figure 31.32.
	renesas.MSTP.MSTPCRB.ClearBits(spi.mstpMask)
	bus := spi.Bus
	bus.SPCR.Set(0)
	bus.SSLP.Set(0)
	bus.SPPCR.Set(renesas.SPI0_SPPCR_MOIFE_Msk)
	bus.SPBR.Set(spbr)
	bus.SPDCR.Set(spiSPDCR_SPBYT)
	bus.SPCKD.Set(0)
	bus.SSLND.Set(0)
	bus.SPND.Set(0)
	bus.SPCR2.Set(renesas.SPI0_SPCR2_SCKASE_Msk)

	cmd := uint16(config.Mode&1)<<renesas.SPI0_SPCMD0_CPHA_Pos |
		uint16(config.Mode>>1&1)<<renesas.SPI0_SPCMD0_CPOL_Pos |
		uint16(brdv)<<renesas.SPI0_SPCMD0_BRDV_Pos |
		7<<renesas.SPI0_SPCMD0_SPB_Pos
	if config.LSBFirst {
		cmd |= renesas.SPI0_SPCMD0_LSBF_Msk
	}
	bus.SPCMD0.Set(cmd)

	spi.data().Get()
	bus.SPSR.Get()
	bus.SPSR.Set(0)

	configurePeripheralPin(config.SCK, pselSPI, 0)
	configurePeripheralPin(config.SDO, pselSPI, 0)
	configurePeripheralPin(config.SDI, pselSPI, 0)

	bus.SPCR.Set(renesas.SPI0_SPCR_MSTR_Msk | renesas.SPI0_SPCR_SPE_Msk)
	return nil
}

// spiBitRate returns the SPBR and BRDV values for the fastest rate at or
// below br (R01UH0887 section 31.2.6). It fails below PCLKA / 4096.
func spiBitRate(br uint32) (spbr uint8, brdv uint8, ok bool) {
	if br == 0 {
		return 0, 0, false
	}
	if br > spiMaxFrequency {
		br = spiMaxFrequency
	}
	for brdv = 0; brdv <= 3; brdv++ {
		div := 2 * br << brdv
		n := (spiClockFrequency + div - 1) / div
		if n <= 256 {
			return uint8(n - 1), brdv, true
		}
	}
	return 0, 0, false
}

// SetBaudRate sets the SPI clock to the fastest rate at or below br.
func (spi *SPI) SetBaudRate(br uint32) error {
	spbr, brdv, ok := spiBitRate(br)
	if !ok {
		return errSPIFrequencyTooLow
	}
	bus := spi.Bus

	// SPBR and BRDV can only be written while SPE is 0 (R01UH0887 section 31.2.6).
	spcr := bus.SPCR.Get()
	if spcr&renesas.SPI0_SPCR_SPE_Msk != 0 {
		for bus.SPSR.HasBits(renesas.SPI0_SPSR_IDLNF_Msk) {
		}
		bus.SPCR.Set(spcr &^ renesas.SPI0_SPCR_SPE_Msk)
	}
	bus.SPBR.Set(spbr)
	bus.SPCMD0.ReplaceBits(uint16(brdv), renesas.SPI0_SPCMD0_BRDV_Msk>>renesas.SPI0_SPCMD0_BRDV_Pos, renesas.SPI0_SPCMD0_BRDV_Pos)
	bus.SPCR.Set(spcr)
	return nil
}

// GetBaudRate returns the current SPI clock rate.
func (spi *SPI) GetBaudRate() uint32 {
	spbr := uint32(spi.Bus.SPBR.Get())
	brdv := uint32(spi.Bus.SPCMD0.Get()&renesas.SPI0_SPCMD0_BRDV_Msk) >> renesas.SPI0_SPCMD0_BRDV_Pos
	return spiClockFrequency / (2 * (spbr + 1) << brdv)
}

// Transfer writes w and returns the byte read at the same time.
func (spi *SPI) Transfer(w byte) (byte, error) {
	bus := spi.Bus
	for !bus.SPSR.HasBits(renesas.SPI0_SPSR_SPTEF_Msk) {
	}
	spi.data().Set(w)
	for !bus.SPSR.HasBits(renesas.SPI0_SPSR_SPRF_Msk) {
	}
	return spi.data().Get(), nil
}

// data returns SPDR for byte access, which SPDCR.SPBYT selects.
func (spi *SPI) data() *volatile.Register8 {
	return (*volatile.Register8)(unsafe.Pointer(&spi.Bus.SPDR))
}
