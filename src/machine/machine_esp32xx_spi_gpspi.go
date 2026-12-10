//go:build esp32s3 || esp32c3 || esp32c5 || esp32c6 || esp32p4

package machine

import (
	"device/esp"
	"errors"
)

var (
	ErrInvalidSPIBus  = errors.New("machine: SPI bus is invalid")
	ErrInvalidSPIMode = errors.New("machine: SPI mode is invalid")
)

// SPIConfig is used to store config info for SPI.
type SPIConfig struct {
	Frequency uint32
	SCK       Pin   // Serial Clock
	SDO       Pin   // Serial Data Out (MOSI)
	SDI       Pin   // Serial Data In  (MISO)
	CS        Pin   // Chip Select (optional)
	LSBFirst  bool  // MSB is default
	Mode      uint8 // Mode0 is default
}

// spiMode holds the clock idle edge and the clock output edge of an SPI mode.
// spiModeValid is clear for an unknown mode.
type spiMode uint8

const (
	spiModeIdleEdge spiMode = 1 << iota
	spiModeOutEdge
	spiModeValid
)

func spiModeFor(mode uint8) spiMode {
	switch mode {
	case Mode0:
		return spiModeValid
	case Mode1:
		return spiModeValid | spiModeOutEdge
	case Mode2:
		return spiModeValid | spiModeIdleEdge | spiModeOutEdge
	case Mode3:
		return spiModeValid | spiModeIdleEdge
	default:
		return 0
	}
}

func (m spiMode) idleEdge() uint32 {
	return uint32(m & spiModeIdleEdge)
}

func (m spiMode) outEdge() uint32 {
	return uint32(m&spiModeOutEdge) >> 1
}

// csSetup is 1 in modes 1 and 3, where the first SCK edge comes with CS.
// It adds one SPI clock between them. See ESP-IDF spi_ll_master_set_cs_setup.
func (m spiMode) csSetup() uint32 {
	return m.idleEdge() ^ m.outEdge()
}

// freqToClockDiv computes the SPI bus clock divider register value.
// spiClockFreq is the SPI source clock of each chip.
func freqToClockDiv(hz uint32) uint32 {
	if hz >= spiClockFreq { // maximum frequency
		return 1 << 31
	}
	if hz < (spiClockFreq / (16 * 64)) { // minimum frequency
		return 15<<18 | 63<<12 | 31<<6 | 63 // pre=15, n=63
	}

	// Iterate all 16 prescaler options looking for an exact match
	// or the smallest error.
	var bestPre, bestN, bestErr uint32
	bestN = 1
	bestErr = 0xffffffff
	q := uint32(float32(spiClockFreq)/float32(hz) + float32(0.5))
	for p := uint32(0); p < 16; p++ {
		n := q/(p+1) - 1
		if n < 1 { // prescaler became too large, stop enum
			break
		}
		if n > 63 { // prescaler too small, skip to next
			continue
		}

		freq := spiClockFreq / ((p + 1) * (n + 1))
		if freq == hz { // exact match
			return p<<18 | n<<12 | (n/2)<<6 | n
		}

		var err uint32
		if freq < hz {
			err = hz - freq
		} else {
			err = freq - hz
		}
		if err < bestErr {
			bestErr = err
			bestPre = p
			bestN = n
		}
	}

	return bestPre<<18 | bestN<<12 | (bestN/2)<<6 | bestN
}

// spiBus holds the GPIO matrix signals of one SPI bus.
type spiBus struct {
	sckOut, sdoOut, sdiIn, csOut uint32
}

// Configure configures the SPI bus for use.
func (spi *SPI) Configure(config SPIConfig) error {
	bus, ok := spiBusFor(spi.Bus)
	if !ok {
		return ErrInvalidSPIBus
	}
	if config.Frequency == 0 {
		config.Frequency = 4 * MHz
	}
	// A zero CS is GPIO0, so treat it as unset.
	if config.CS == 0 {
		config.CS = NoPin
	}
	mode := spiModeFor(config.Mode)
	if mode&spiModeValid == 0 {
		return ErrInvalidSPIMode
	}
	enableSPIClock(spi.Bus)
	if err := spi.configure(config, bus, mode); err != nil {
		return err
	}
	// Route the pins through the GPIO matrix.
	if config.SDI != NoPin {
		config.SDI.Configure(PinConfig{Mode: PinInput})
		inFunc(bus.sdiIn).Set(esp.GPIO_FUNC_IN_SEL_CFG_SEL | uint32(config.SDI))
	}
	if config.SDO != NoPin {
		config.SDO.Configure(PinConfig{Mode: PinOutput})
		config.SDO.outFunc().Set(bus.sdoOut)
	}
	if config.SCK != NoPin {
		config.SCK.Configure(PinConfig{Mode: PinOutput})
		config.SCK.outFunc().Set(bus.sckOut)
	}
	if config.CS != NoPin {
		config.CS.Configure(PinConfig{Mode: PinOutput})
		config.CS.outFunc().Set(bus.csOut)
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
