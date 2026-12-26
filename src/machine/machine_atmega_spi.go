//go:build avr && (atmega || atmega32u4)

package machine

import (
	"device/avr"
	"errors"
	"runtime/volatile"
	"unsafe"
)

// SPIConfig is used to store config info for SPI.
type SPIConfig struct {
	Frequency uint32
	LSBFirst  bool
	Mode      uint8
}

// SPI is for the Serial Peripheral Interface
// Data is taken from http://ww1.microchip.com/downloads/en/DeviceDoc/ATmega48A-PA-88A-PA-168A-PA-328-P-DS-DS40002061A.pdf page 169 and following
type SPI struct {
	// The registers for the SPIx port set by the chip
	spcr *volatile.Register8
	spdr *volatile.Register8
	spsr *volatile.Register8

	spcrR0   byte
	spcrR1   byte
	spcrCPHA byte
	spcrCPOL byte
	spcrDORD byte
	spcrSPE  byte
	spcrMSTR byte

	spsrI2X  byte
	spsrSPIF byte

	// The io pins for the SPIx port set by the chip
	sck Pin
	sdi Pin
	sdo Pin
	cs  Pin
}

// SPI0 is the SPI peripheral. The atmega328pb also has SPI1.
var SPI0 = &SPI{
	spcr: avr.SPCR,
	spdr: avr.SPDR,
	spsr: avr.SPSR,

	spcrR0:   avr.SPCR_SPR0,
	spcrR1:   avr.SPCR_SPR1,
	spcrCPHA: avr.SPCR_CPHA,
	spcrCPOL: avr.SPCR_CPOL,
	spcrDORD: avr.SPCR_DORD,
	spcrSPE:  avr.SPCR_SPE,
	spcrMSTR: avr.SPCR_MSTR,

	spsrI2X:  avr.SPSR_SPI2X,
	spsrSPIF: avr.SPSR_SPIF,

	sck: spi0SCK,
	sdo: spi0SDO,
	sdi: spi0SDI,
	cs:  spi0CS,
}

// Configure is intended to setup the SPI interface.
func (s *SPI) Configure(config SPIConfig) error {

	// This is only here to help catch a bug with the configuration
	// where a machine missed a value.
	if s.spcr == (*volatile.Register8)(unsafe.Pointer(uintptr(0))) ||
		s.spsr == (*volatile.Register8)(unsafe.Pointer(uintptr(0))) ||
		s.spdr == (*volatile.Register8)(unsafe.Pointer(uintptr(0))) ||
		s.sck == 0 || s.sdi == 0 || s.sdo == 0 {
		return errSPIInvalidMachineConfig
	}

	// Make the defaults meaningful
	if config.Frequency == 0 {
		config.Frequency = 4000000
	}
	x2, spr, ok := spiRate(config.Frequency)
	if !ok {
		return errSPIFrequencyTooLow
	}

	// Default all port configuration bits to 0 for simplicity
	s.spcr.Set(0)
	s.spsr.Set(0)

	// Setup pins output configuration
	s.sck.Configure(PinConfig{Mode: PinOutput})
	s.sdi.Configure(PinConfig{Mode: PinInput})
	s.sdo.Configure(PinConfig{Mode: PinOutput})

	// Prevent CS glitches if the pin is enabled Low (0, default)
	s.cs.High()
	// If the CS pin is not configured as output the SPI port operates in
	// slave mode.
	s.cs.Configure(PinConfig{Mode: PinOutput})

	s.setRate(x2, spr)

	switch config.Mode {
	case Mode1:
		s.spcr.SetBits(s.spcrCPHA)
	case Mode2:
		s.spcr.SetBits(s.spcrCPOL)
	case Mode3:
		s.spcr.SetBits(s.spcrCPHA | s.spcrCPOL)
	default: // default is mode 0
	}

	if config.LSBFirst {
		s.spcr.SetBits(s.spcrDORD)
	}

	// enable SPI, set controller, set clock rate
	s.spcr.SetBits(s.spcrSPE | s.spcrMSTR)

	return nil
}

var errSPIFrequencyTooLow = errors.New("spi: frequency too low")

// spiRate returns the SPI2X and SPR bits for the fastest SCK at or below hz.
// SCK is fosc / (2 << i), ATmega328P datasheet table 18-5.
func spiRate(hz uint32) (x2 bool, spr uint8, ok bool) {
	f := CPUFrequency()
	for i := uint8(0); i < 7; i++ {
		q := f >> (i + 1)
		if q < hz || q == hz && f&(2<<i-1) == 0 {
			return i%2 == 0 && i < 6, i / 2, true
		}
	}
	return false, 0, false
}

func (s *SPI) setRate(x2 bool, spr uint8) {
	spcr := s.spcr.Get() &^ (s.spcrR0 | s.spcrR1)
	if spr&1 != 0 {
		spcr |= s.spcrR0
	}
	if spr&2 != 0 {
		spcr |= s.spcrR1
	}
	s.spcr.Set(spcr)
	if x2 {
		s.spsr.Set(s.spsrI2X)
	} else {
		s.spsr.Set(0)
	}
}

// SetBaudRate sets the SPI clock to the fastest rate at or below br.
func (s *SPI) SetBaudRate(br uint32) error {
	x2, spr, ok := spiRate(br)
	if !ok {
		return errSPIFrequencyTooLow
	}
	s.setRate(x2, spr)
	return nil
}

// GetBaudRate returns the current SPI clock rate.
func (s *SPI) GetBaudRate() uint32 {
	var spr uint8
	if s.spcr.HasBits(s.spcrR0) {
		spr |= 1
	}
	if s.spcr.HasBits(s.spcrR1) {
		spr |= 2
	}
	shift := 2 + 2*spr
	if spr == 3 {
		shift = 7
	}
	if s.spsr.HasBits(s.spsrI2X) {
		shift--
	}
	return CPUFrequency() >> shift
}

// Transfer writes the byte into the register and returns the read content
func (s *SPI) Transfer(b byte) (byte, error) {
	s.spdr.Set(uint8(b))

	for !s.spsr.HasBits(s.spsrSPIF) {
	}

	return byte(s.spdr.Get()), nil
}
