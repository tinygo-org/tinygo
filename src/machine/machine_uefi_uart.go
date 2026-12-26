//go:build uefi

package machine

import (
	deviceuefi "device/uefi"
)

// UART reads from ConIn and writes to ConOut of the UEFI system table.
type UART struct {
	// buf holds the UTF-8 bytes of the last key read from ConIn that ReadByte
	// has not returned yet. A key is one UTF-16 code unit, so it takes at most
	// 3 bytes.
	buf  [3]byte
	head int
	tail int
}

var (
	DefaultUART = UART0
	UART0       = &_UART0
	_UART0      = UART{}
)

func (uart *UART) Configure(config UARTConfig) error {
	return nil
}

func (uart *UART) WriteByte(c byte) error {
	if c == '\n' {
		buf := [3]deviceuefi.CHAR16{'\r', '\n', 0}
		deviceuefi.ST().ConOut.OutputString(&buf[0])
		return nil
	}
	buf := [2]deviceuefi.CHAR16{deviceuefi.CHAR16(c), 0}
	deviceuefi.ST().ConOut.OutputString(&buf[0])
	return nil
}

func (uart *UART) Write(data []byte) (n int, err error) {
	for _, c := range data {
		uart.WriteByte(c)
	}
	return len(data), nil
}

func (uart *UART) Buffered() int {
	uart.readKey()
	return uart.tail - uart.head
}

func (uart *UART) ReadByte() (byte, error) {
	uart.readKey()
	if uart.head == uart.tail {
		return 0, errNoByte
	}
	c := uart.buf[uart.head]
	uart.head++
	return c, nil
}

// readKey moves the next waiting key, if any, into buf. Keys without a
// character, such as the arrow keys, are skipped. Enter arrives as a carriage
// return and is passed on as '\n', the inverse of WriteByte.
//
// It polls ReadKeyStroke instead of calling CheckEvent on WaitForKey, because
// CheckEvent clears the event when it reports a key, so a later check would
// miss a key that is still waiting.
func (uart *UART) readKey() {
	if uart.head < uart.tail {
		return
	}
	conIn := deviceuefi.ST().ConIn
	if conIn == nil {
		return
	}
	for {
		var key deviceuefi.EFI_INPUT_KEY
		if conIn.ReadKeyStroke(&key) != deviceuefi.EFI_SUCCESS {
			return
		}
		c := uint16(key.UnicodeChar)
		switch {
		case c == 0:
			continue
		case c == '\r':
			uart.buf[0] = '\n'
			uart.tail = 1
		case c < 0x80:
			uart.buf[0] = byte(c)
			uart.tail = 1
		case c < 0x800:
			uart.buf[0] = 0xc0 | byte(c>>6)
			uart.buf[1] = 0x80 | byte(c)&0x3f
			uart.tail = 2
		case c >= 0xd800 && c < 0xe000:
			// A lone surrogate is not a character.
			continue
		default:
			uart.buf[0] = 0xe0 | byte(c>>12)
			uart.buf[1] = 0x80 | byte(c>>6)&0x3f
			uart.buf[2] = 0x80 | byte(c)&0x3f
			uart.tail = 3
		}
		uart.head = 0
		return
	}
}
