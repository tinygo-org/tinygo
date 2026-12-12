//go:build esp32c3 || esp32c5 || esp32c6 || esp32s3

package machine

import (
	"unsafe"
)

/*
#include <stdint.h>
extern int esp_rom_spiflash_read(uint32_t src_addr, uint32_t *data, uint32_t len);
extern int esp_rom_spiflash_write(uint32_t dest_addr, const uint32_t *data, uint32_t len);
extern int esp_rom_spiflash_erase_sector(uint32_t sector_num);
extern int esp_rom_spiflash_unlock(void);
extern void Cache_Invalidate_Addr(uint32_t addr, uint32_t size);
*/
import "C"

//go:extern rom_spiflash_legacy_data
var romSpiflashLegacyData *romSpiflashChip

var flashSizeSet bool

// setFlashSize gives the ROM flash routines the chip size from the image
// header, as update_flash_config in the esp-idf bootloader does.
func setFlashSize() {
	if flashSizeSet {
		return
	}
	flashSizeSet = true
	var header uint32
	if C.esp_rom_spiflash_read(flashImageOffset, (*C.uint32_t)(unsafe.Pointer(&header)), 4) != 0 {
		return
	}
	// The upper nibble of byte 3 is the flash size, 0 is 1 MB.
	size := header >> 28
	if byte(header) == 0xE9 && size <= 7 {
		romSpiflashLegacyData.chipSize = 1 << 20 << size
	}
}

func (f flashBlockDevice) writeAt(p []byte, off int64) (n int, err error) {
	if readAddress(off)+uintptr(len(p)) > FlashDataEnd() {
		return 0, errFlashCannotWritePastEOF
	}

	address := writeAddress(off)
	padded := flashPad(p, int(f.WriteBlockSize()))

	state, multicore := flashSafeEnter()
	defer flashSafeExit(state, multicore)

	setFlashSize()
	C.esp_rom_spiflash_unlock()
	res := C.esp_rom_spiflash_write(C.uint32_t(address), (*C.uint32_t)(unsafe.Pointer(&padded[0])), C.uint32_t(len(padded)))
	C.Cache_Invalidate_Addr(C.uint32_t(readAddress(off)), C.uint32_t(len(padded)))
	if res != 0 {
		return 0, errFlashCannotWriteData
	}

	return len(padded), nil
}

func (f flashBlockDevice) eraseBlocks(start, length int64) error {
	address := writeAddress(start * f.EraseBlockSize())
	if readAddress((start+length)*f.EraseBlockSize()) > FlashDataEnd() {
		return errFlashCannotErasePastEOF
	}

	state, multicore := flashSafeEnter()
	defer flashSafeExit(state, multicore)

	setFlashSize()
	C.esp_rom_spiflash_unlock()
	sector := address / uint32(f.EraseBlockSize())

	for i := int64(0); i < length; i++ {
		res := C.esp_rom_spiflash_erase_sector(C.uint32_t(sector + uint32(i)))
		C.Cache_Invalidate_Addr(C.uint32_t(readAddress((start+i)*f.EraseBlockSize())), C.uint32_t(f.EraseBlockSize()))
		if res != 0 {
			return errFlashCannotErasePage
		}
	}

	return nil
}
