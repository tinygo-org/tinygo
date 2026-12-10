//go:build esp32 || esp32c3 || esp32c5 || esp32c6 || esp32p4 || esp32s3

package machine

import (
	"internal/byteorder"
	"runtime/volatile"
)

// Transfer writes and reads a single byte.
func (spi *SPI) Transfer(w byte) (byte, error) {
	spi.setBitLen(7)
	spi.Bus.W[0].Set(uint32(w))
	spi.start()
	return byte(spi.Bus.W[0].Get()), nil
}

// Tx writes w and reads into r. The shorter slice is padded with zeros or
// its extra input is discarded.
func (spi *SPI) Tx(w, r []byte) error {
	toTransfer := len(w)
	if len(r) > toTransfer {
		toTransfer = len(r)
	}
	for toTransfer > 0 {
		// Chunk 64 bytes at a time.
		chunkSize := toTransfer
		if chunkSize > 64 {
			chunkSize = 64
		}
		spiTxFillBuffer(&spi.Bus.W, w)
		spi.setBitLen(uint32(chunkSize)*8 - 1)
		spi.start()

		// Read rx buffer.
		rxSize := 64
		if rxSize > len(r) {
			rxSize = len(r)
		}
		for i := 0; i < rxSize; i++ {
			r[i] = byte(spi.Bus.W[i/4].Get() >> ((i % 4) * 8))
		}

		// Drop the bytes that were sent and received.
		if len(w) < chunkSize {
			w = nil
		} else {
			w = w[chunkSize:]
		}
		if len(r) < chunkSize {
			r = nil
		} else {
			r = r[chunkSize:]
		}
		toTransfer -= chunkSize
	}
	return nil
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
