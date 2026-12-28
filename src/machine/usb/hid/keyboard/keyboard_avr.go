//go:build avr

package keyboard

/*
#include <stdint.h>

static inline uint16_t read_flash(uint16_t addr) {
	return *(const __flash uint16_t *)addr;
}
*/
import "C"

import "unsafe"

// Constants use RAM on AVR, so keep the tables in flash.
//
//go:section .progmem.ascii
var asciiFlash = ascii

//go:section .progmem.iso88591
var iso88591Flash = iso88591

func asciiKeycode(i uint16) Keycode    { return readFlash(&asciiFlash[i]) }
func iso88591Keycode(i uint16) Keycode { return readFlash(&iso88591Flash[i]) }

func readFlash(p *Keycode) Keycode {
	return Keycode(C.read_flash(C.uint16_t(uintptr(unsafe.Pointer(p)))))
}
