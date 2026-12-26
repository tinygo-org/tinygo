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

//go:extern esp_rom_spiflash_config_clk
var romSpiflashConfigClk [0]byte

// Extra wait cycles the ROM flash functions add: [0] SPI0, [1] SPI1.
//
//go:extern g_rom_spiflash_dummy_len_plus
var romSpiflashExtraWait [2]uint8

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

var flashReady bool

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

// initFlash makes the ROM functions wait for the chip and gives them the chip size
// from the image header. It overwrites flashBuf.
func initFlash() {
	if flashReady {
		return
	}
	flashReady = true

	// With extra wait cycles the ROM does not wait for the chip. 20MHz needs none, see
	// ESP_ROM_SPIFLASH_DUMMY_LEN_PLUS_20M in esp-idf components/esp_rom/esp32/include/esp32/rom/spi_flash.h.
	if romSpiflashExtraWait[1] != 0 {
		runFlashCall(&romSpiflashConfigClk, 4, 1, 0) // SPI1 at 80MHz / 4
		romSpiflashExtraWait[1] = 0
	}

	// Set the chip size like update_flash_config in the esp-idf bootloader.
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
	initFlash()
	address := uintptr(writeAddress(off))
	buf := unsafe.Slice((*byte)(unsafe.Pointer(&flashBuf[0])), len(flashBuf)*4)

	for n < len(p) {
		// The ROM needs a 4 byte aligned address and length, see esp-idf
		// components/esp_rom/include/esp_rom_spiflash.h. Writing 0xff changes nothing.
		for i := range buf {
			buf[i] = 0xff
		}
		start := address + uintptr(n)
		pad := start % writeBlockSize
		chunk := copy(buf[pad:], p[n:])
		size := (pad + uintptr(chunk) + writeBlockSize - 1) &^ (writeBlockSize - 1)
		if runFlashCall(&romSpiflashWrite, start-pad, uintptr(unsafe.Pointer(&flashBuf[0])), size) != 0 {
			return n, errFlashCannotWriteData
		}
		n += chunk
	}

	return n, nil
}

func (f flashBlockDevice) eraseBlocks(start, length int64) error {
	address := writeAddress(start * f.EraseBlockSize())
	initFlash()
	sector := uintptr(address / uint32(f.EraseBlockSize()))
	for i := uintptr(0); i < uintptr(length); i++ {
		if runFlashCall(&romSpiflashEraseSector, sector+i, 0, 0) != 0 {
			return errFlashCannotErasePage
		}
	}

	return nil
}
