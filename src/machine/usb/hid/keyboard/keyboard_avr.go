//go:build avr

package keyboard

import (
	"device/avr"
	"machine/usb/hid"
	"runtime/interrupt"
	"unsafe"
)

// queue waits for space, because the queue is small on AVR. It drops the report
// after about 0.2s if the host does not read.
func (kb *keyboard) queue(b []byte) {
	for i := uint16(0); i < 50000; i++ {
		mask := interrupt.Disable()
		done := true
		if kb.waitTxc {
			done = kb.buf.Put(b)
		} else {
			kb.waitTxc = true
			hid.SendUSBPacket(b)
		}
		interrupt.Restore(mask)
		if done {
			return
		}
	}
}

// Constants use RAM on AVR, so keep the tables in flash.
//
//go:section .progmem.ascii
var asciiFlash = ascii

//go:section .progmem.iso88591
var iso88591Flash = iso88591

func asciiKeycode(i uint16) Keycode    { return readFlash(&asciiFlash[i]) }
func iso88591Keycode(i uint16) Keycode { return readFlash(&iso88591Flash[i]) }

func readFlash(p *Keycode) Keycode {
	return Keycode(avr.AsmFull(`
		push r30
		push r31
		movw r30, {addr}
		lpm r0, Z+
		lpm r31, Z
		mov r30, r0
		movw {}, r30
		pop r31
		pop r30
	`, map[string]interface{}{"addr": uintptr(unsafe.Pointer(p))}))
}
