//go:build esp32s3 || esp32c3 || esp32c5 || esp32c6 || esp32p4

package machine

import (
	"errors"
	"internal/byteorder"
	"runtime/volatile"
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

// clockDivToFreq returns the SCK frequency of a SPI_CLOCK_REG value.
func clockDivToFreq(v uint32) uint32 {
	if v&(1<<31) != 0 {
		return spiClockFreq
	}
	return spiClockFreq / ((v>>18&0xf + 1) * (v>>12&0x3f + 1))
}

// spiTxFillBuffer writes data from w into the 16-word (64-byte) SPI
// hardware transfer buffer. Unused words are zeroed so that no stale
// data from a previous transfer is sent when w is shorter than 64 bytes.
func spiTxFillBuffer(buf *[16]volatile.Register32, w []byte) {
	if len(w) >= len(buf)*4 {
		// We can fill the entire 64-byte transfer buffer with data.
		// This loop is slightly faster than the loop below.
		for i := 0; i < len(buf); i++ {
			word := byteorder.LEUint32(w[i*4:])
			buf[i].Set(word)
		}
	} else {
		// We can't fill the entire transfer buffer, so we need to be a bit
		// more careful.
		// Note that parts of the transfer buffer that aren't used still
		// need to be set to zero, otherwise we might be transferring
		// garbage from a previous transmission if w is smaller than r.
		for i := 0; i < len(buf); i++ {
			var word uint32
			if i*4+3 < len(w) {
				word |= uint32(w[i*4+3]) << 24
			}
			if i*4+2 < len(w) {
				word |= uint32(w[i*4+2]) << 16
			}
			if i*4+1 < len(w) {
				word |= uint32(w[i*4+1]) << 8
			}
			if i*4+0 < len(w) {
				word |= uint32(w[i*4+0]) << 0
			}
			buf[i].Set(word)
		}
	}
}
