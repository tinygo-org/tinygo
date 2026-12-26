//go:build esp32 || esp32c3 || esp32c5 || esp32c6 || esp32s3

package machine

import (
	"unsafe"
)

// compile-time check for ensuring we fulfill BlockDevice interface
var _ BlockDevice = flashBlockDevice{}

var Flash flashBlockDevice

type flashBlockDevice struct {
}

// ReadAt reads the given number of bytes from the block device.
func (f flashBlockDevice) ReadAt(p []byte, off int64) (n int, err error) {
	if !flashInRange(off, int64(len(p)), f.Size()) {
		return 0, errFlashCannotReadPastEOF
	}

	data := unsafe.Slice((*byte)(unsafe.Add(unsafe.Pointer(FlashDataStart()), off)), len(p))
	copy(p, data)

	return len(p), nil
}

// WriteAt writes the given number of bytes to the block device.
// Only word (32 bits) length data can be programmed.
// It must not be called from an interrupt or with interrupts disabled.
// If the length of p is not long enough it will be padded with 0xFF bytes.
// This method assumes that the destination is already erased.
func (f flashBlockDevice) WriteAt(p []byte, off int64) (n int, err error) {
	if !flashInRange(off, int64(len(p)), f.Size()) {
		return 0, errFlashCannotWritePastEOF
	}
	if len(p) == 0 {
		return 0, nil
	}
	return f.writeAt(p, off)
}

// Size returns the number of bytes in this block device.
func (f flashBlockDevice) Size() int64 {
	return int64(FlashDataEnd() - FlashDataStart())
}

const writeBlockSize = 4

// WriteBlockSize returns the block size in which data can be written to
// memory. It can be used by a client to optimize writes, non-aligned writes
// should always work correctly.
func (f flashBlockDevice) WriteBlockSize() int64 {
	return writeBlockSize
}

const eraseBlockSizeValue = 1 << 12

func eraseBlockSize() int64 {
	return eraseBlockSizeValue
}

// EraseBlockSize returns the smallest erasable area on this particular chip
// in bytes. This is used for the block size in EraseBlocks.
func (f flashBlockDevice) EraseBlockSize() int64 {
	return eraseBlockSize()
}

// EraseBlocks erases the given number of blocks. An implementation may
// transparently coalesce ranges of blocks into larger bundles if the chip
// supports this. The start and len parameters are in block numbers, use
// EraseBlockSize to map addresses to blocks.
// It must not be called from an interrupt or with interrupts disabled.
func (f flashBlockDevice) EraseBlocks(start, length int64) error {
	if !flashInRange(start, length, f.Size()/f.EraseBlockSize()) {
		return errFlashCannotErasePastEOF
	}
	return f.eraseBlocks(start, length)
}

// return the correct address to be used for reads
func readAddress(off int64) uintptr {
	return FlashDataStart() + uintptr(off)
}

// Physical flash offset of FlashDataStart, set by the linker script.
//
//go:extern __flash_data_phys
var flashDataPhys [0]byte

// return the correct physical address to be used for write/erase
func writeAddress(off int64) uint32 {
	return uint32(uintptr(unsafe.Pointer(&flashDataPhys))) + uint32(off)
}

// romSpiflashChip matches esp_rom_spiflash_chip_t in esp-idf
// components/esp_rom/include/esp_rom_spiflash.h.
type romSpiflashChip struct {
	deviceID   uint32
	chipSize   uint32
	blockSize  uint32
	sectorSize uint32
	pageSize   uint32
	statusMask uint32
}
