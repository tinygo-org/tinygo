//go:build rp2040 || rp2350

package machine

import (
	"unsafe"
)

// EnterBootloader should perform a system reset in preparation
// to switch to the bootloader to flash new firmware.
func EnterBootloader() {
	enterBootloader()
}

// 13 = 1 + FLASH_RUID_DUMMY_BYTES(4) + FLASH_RUID_DATA_BYTES(8)
var deviceIDBuf [13]byte

// DeviceID returns an identifier that is unique within
// a particular chipset.
//
// The identity is one burnt into the MCU itself, or the
// flash chip at time of manufacture.
//
// It's possible that two different vendors may allocate
// the same DeviceID, so callers should take this into
// account if needing to generate a globally unique id.
//
// The length of the hardware ID is vendor-specific, but
// 8 bytes (64 bits) is common.
func DeviceID() []byte {
	deviceIDBuf[0] = 0x4b // FLASH_RUID_CMD

	err := doFlashCommand(deviceIDBuf[:], deviceIDBuf[:])
	if err != nil {
		panic(err)
	}

	return deviceIDBuf[5:13]
}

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

	data := unsafe.Slice((*byte)(unsafe.Pointer(readAddress(off))), len(p))
	copy(p, data)

	return len(p), nil
}

// WriteAt writes the given number of bytes to the block device.
// This method assumes that the destination is already erased.
// With scheduler=cores this must not be called from an interrupt handler or with
// interrupts disabled; the GC stop-the-world path has the same constraint (see #5610).
func (f flashBlockDevice) WriteAt(p []byte, off int64) (n int, err error) {
	if !flashInRange(off, int64(len(p)), f.Size()) {
		return 0, errFlashCannotWritePastEOF
	}
	if len(p) == 0 {
		return 0, nil
	}
	// XIP (0x10000000 to 0x1fffffff) cannot be read while the ROM programs the flash
	// (RP2040 datasheet 2.2.1 and 2.8.3.1.3, RP2350 datasheet 2.2 and 5.4.8.9).
	inXIP := uintptr(unsafe.Pointer(&p[0]))>>28 == memoryStart>>28
	// flash_range_program needs a 256-byte aligned address and length
	// (RP2040 datasheet 2.8.3.1.3, RP2350 datasheet 5.4.8.11).
	if !inXIP && off%writeBlockSize == 0 && len(p)%writeBlockSize == 0 {
		f.writePages(p, off)
		return len(p), nil
	}
	start := off &^ (writeBlockSize - 1)
	end := (off + int64(len(p)) + writeBlockSize - 1) &^ (writeBlockSize - 1)
	buf := make([]byte, end-start)
	for i := range buf {
		buf[i] = 0xff
	}
	copy(buf[off-start:], p)
	f.writePages(buf, start)
	return len(p), nil
}

// Size returns the number of bytes in this block device.
func (f flashBlockDevice) Size() int64 {
	return int64(FlashDataEnd() - FlashDataStart())
}

const writeBlockSize = 1 << 8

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
// With scheduler=cores this must not be called from an interrupt handler or with
// interrupts disabled; the GC stop-the-world path has the same constraint (see #5610).
func (f flashBlockDevice) EraseBlocks(start, length int64) error {
	if !flashInRange(start, length, f.Size()/f.EraseBlockSize()) {
		return errFlashCannotErasePastEOF
	}
	return f.eraseBlocks(start, length)
}

// return the correct address to be used for write
func writeAddress(off int64) uintptr {
	return readAddress(off) - uintptr(memoryStart)
}

// return the correct address to be used for reads
func readAddress(off int64) uintptr {
	return FlashDataStart() + uintptr(off)
}
