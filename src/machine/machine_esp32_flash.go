//go:build esp32

package machine

import (
	"unsafe"
)

// ROM addresses are in targets/esp32.ld.

//go:extern esp_rom_spiflash_read
var romSpiflashRead [0]byte

//go:extern esp_rom_spiflash_write
var romSpiflashWrite [0]byte

//go:extern esp_rom_spiflash_erase_sector
var romSpiflashEraseSector [0]byte

//go:extern g_rom_flashchip
var romFlashChip romSpiflashChip

// tinygo_esp32FlashCall in esp32.S runs fn(a, b, c) from IRAM with the flash
// cache off, as the cache cannot read flash during a SPI1 flash operation.
//
//export tinygo_esp32FlashCall
func flashCall(fn *[0]byte, a, b, c uintptr, bothCPUs uint32) int32

// Data goes through this DRAM buffer, because flash and PSRAM can not be read
// while the cache is off.
var flashBuf [64]uint32

var flashSizeSet bool

// runFlashCall runs one ROM flash function with the other core parked.
func runFlashCall(fn *[0]byte, a, b, c uintptr) int32 {
	state, multicore := flashSafeEnter()
	defer flashSafeExit(state, multicore)

	bothCPUs := uint32(0)
	if multicore {
		bothCPUs = 1
	}
	return flashCall(fn, a, b, c, bothCPUs)
}

// setFlashSize gives the ROM routines the chip size from the image header, as
// update_flash_config in the esp-idf bootloader does. It uses flashBuf.
func setFlashSize() {
	if flashSizeSet {
		return
	}
	flashSizeSet = true
	if runFlashCall(&romSpiflashRead, flashImageOffset, uintptr(unsafe.Pointer(&flashBuf[0])), 4) == 0 {
		header := flashBuf[0]
		// The upper nibble of byte 3 is the flash size, 0 is 1 MB.
		size := header >> 28
		if byte(header) == 0xE9 && size <= 7 {
			romFlashChip.chipSize = 1 << 20 << size
		}
	}
}

// The ROM unlock in ESP32 can set protection bits, so it is not called.
// See esp_rom_spiflash_clear_bp in esp-idf components/esp_rom/patches/esp_rom_spiflash.c.
func (f flashBlockDevice) writeAt(p []byte, off int64) (n int, err error) {
	if readAddress(off)+uintptr(len(p)) > FlashDataEnd() {
		return 0, errFlashCannotWritePastEOF
	}

	setFlashSize()
	address := uintptr(writeAddress(off))
	padded := flashPad(p, int(f.WriteBlockSize()))
	buf := unsafe.Slice((*byte)(unsafe.Pointer(&flashBuf[0])), len(flashBuf)*4)

	for n < len(padded) {
		chunk := copy(buf, padded[n:])
		if runFlashCall(&romSpiflashWrite, address+uintptr(n), uintptr(unsafe.Pointer(&flashBuf[0])), uintptr(chunk)) != 0 {
			return n, errFlashCannotWriteData
		}
		n += chunk
	}

	return n, nil
}

func (f flashBlockDevice) eraseBlocks(start, length int64) error {
	address := writeAddress(start * f.EraseBlockSize())
	if readAddress((start+length)*f.EraseBlockSize()) > FlashDataEnd() {
		return errFlashCannotErasePastEOF
	}

	setFlashSize()
	sector := uintptr(address / uint32(f.EraseBlockSize()))
	for i := uintptr(0); i < uintptr(length); i++ {
		if runFlashCall(&romSpiflashEraseSector, sector+i, 0, 0) != 0 {
			return errFlashCannotErasePage
		}
	}

	return nil
}
