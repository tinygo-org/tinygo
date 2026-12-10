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

var errSPIFrequencyTooLow = errors.New("spi: frequency too low")

// freqToClockDiv returns the SPI_CLOCK_REG value for the fastest SCK at or
// below hz, from spiClockFreq / ((N+1) * (PRE+1)), ESP32-C3 TRM section 27.7.
func freqToClockDiv(hz uint32) (uint32, bool) {
	if hz == 0 {
		return 0, false
	}
	if hz >= spiClockFreq {
		return 1 << 31, true // SPI_CLK_EQU_SYSCLK
	}
	var best, bestPre, bestN uint32
	for pre := uint32(1); pre <= 16; pre++ {
		// n is N+1, at least 2 so SCK has a high and a low phase.
		n := spiClockFreq / pre / hz
		if (spiClockFreq/pre)%hz != 0 {
			n++
		}
		if n < 2 {
			n = 2
		}
		if n > 64 {
			continue
		}
		if f := spiClockFreq / (pre * n); f > best {
			best, bestPre, bestN = f, pre, n
		}
	}
	if best == 0 {
		return 0, false
	}
	n := bestN - 1
	return (bestPre-1)<<18 | n<<12 | ((n+1)/2-1)<<6 | n, true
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
	if _, ok := freqToClockDiv(config.Frequency); !ok {
		return errSPIFrequencyTooLow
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

// SetBaudRate sets the SPI clock to the fastest rate at or below br.
func (spi *SPI) SetBaudRate(br uint32) error {
	div, ok := freqToClockDiv(br)
	if !ok {
		return errSPIFrequencyTooLow
	}
	for spi.Bus.GetCMD_USR() != 0 {
	}
	spi.Bus.CLOCK.Set(div)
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
