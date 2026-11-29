// Repl is a small monitor that reads and writes memory mapped registers over
// the serial port.
//
// The design of the command set is heavily inspired by the BitScope Virtual
// Machine, https://docs.bitscope.com/virtual-machine/.
//
// Each command is one character. The monitor echoes each character that it
// receives, and ignores characters that are not commands.
//
// The monitor has two registers. dr holds data, and ar holds an address.
// Loads and stores use the native register width of the target: 8 bits on
// AVR, and 32 bits on other targets.
//
// # Commands
//
//	[         set dr to 0
//	0-9 a-f   shift a hex digit into dr, so [20] sets dr to 0x20
//	@         copy dr to ar
//	s         store dr at ar
//	|         store the value at ar OR dr at ar
//	&         store the value at ar AND dr at ar
//	^         store the value at ar XOR dr at ar
//	l         load the value at ar into dr, then print it in hex
//	?         print the name of the device
//
// The hex digits must be lower case. ] is not a command, but it makes the
// value easy to read.
//
// The l and ? commands print a carriage return, the value, and a carriage
// return, after the echo of the command character.
//
// # Connecting
//
//	tinygo flash -target=arduino -monitor ./src/examples/repl
//
// An Arduino Uno resets when the serial port opens or closes. Keep one
// connection open while you work.
//
// # Examples
//
// These examples use the I/O register addresses of the ATmega328P on the
// Arduino Uno. On AVR, the monitor uses data space addresses, so the I/O
// register at I/O address 0x05 (PORTB) is at address 0x25.
//
// Print the device name:
//
//	?
//
// Make D13 (PB5) an output, then turn the LED on:
//
//	[24]@[20]|
//	[25]@[20]|
//
// Toggle the LED. After the first command, ar holds the address of PORTB, so
// the next commands need only the data:
//
//	[25]@[20]^
//	[20]^
//
// Turn the LED off, and do not change the other bits of PORTB:
//
//	[25]@[df]&
//
// Read the input pins of port B (PINB):
//
//	[23]@l
//
// Make a 1 kHz PWM signal with a 25% duty cycle on D9 (OC1A). Timer1 runs in
// fast PWM mode with TOP in ICR1 and a prescaler of 8. Write the high byte of
// each 16-bit register first:
//
//	[24]@[02]|
//	[87]@[07]s
//	[86]@[cf]s
//	[89]@[01]s
//	[88]@[f3]s
//	[80]@[82]s
//	[81]@[1a]s
//
// Then set the duty cycle to 50%:
//
//	[89]@[03]s
//	[88]@[e7]s
package main

import (
	"machine"
	"runtime"
	"runtime/volatile"
	"unsafe"
)

// regBits is 8 on AVR, which has 16-bit pointers, and 32 on other targets.
const regBits = 8 << (2 * (^uintptr(0) >> 16 & 1))

func main() {
	var dr, ar uintptr
	for {
		ch := waitChar()
		switch ch {
		case '[':
			dr = 0
		case '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
			dr = dr<<4 | uintptr(ch-'0')
		case 'a', 'b', 'c', 'd', 'e', 'f':
			dr = dr<<4 | uintptr(ch-'a'+10)
		case '@':
			ar = dr
		case 's':
			store(ar, dr)
		case '|':
			store(ar, load(ar)|dr)
		case '&':
			store(ar, load(ar)&dr)
		case '^':
			store(ar, load(ar)^dr)
		}
		machine.Serial.WriteByte(ch)
		switch ch {
		case 'l':
			dr = load(ar)
			machine.Serial.WriteByte('\r')
			writeHex(dr)
			machine.Serial.WriteByte('\r')
		case '?':
			machine.Serial.WriteByte('\r')
			machine.Serial.Write([]byte(machine.Device))
			machine.Serial.WriteByte('\r')
		}
	}
}

func load(addr uintptr) uintptr {
	if regBits == 8 {
		return uintptr((*volatile.Register8)(unsafe.Pointer(addr)).Get())
	}
	return uintptr((*volatile.Register32)(unsafe.Pointer(addr)).Get())
}

func store(addr, v uintptr) {
	if regBits == 8 {
		(*volatile.Register8)(unsafe.Pointer(addr)).Set(uint8(v))
		return
	}
	(*volatile.Register32)(unsafe.Pointer(addr)).Set(uint32(v))
}

func writeHex(v uintptr) {
	const digits = "0123456789abcdef"
	if regBits == 8 {
		machine.Serial.WriteByte(digits[uint8(v)>>4])
		machine.Serial.WriteByte(digits[uint8(v)&0xf])
		return
	}
	for n := uintptr(regBits / 4); n > 0; n-- {
		machine.Serial.WriteByte(digits[v>>(regBits-4)&0xf])
		v <<= 4
	}
}

func waitChar() uint8 {
	for machine.Serial.Buffered() == 0 {
		runtime.Gosched()
	}
	ch, _ := machine.Serial.ReadByte()
	return ch
}
