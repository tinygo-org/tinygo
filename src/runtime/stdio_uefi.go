//go:build uefi

package runtime

import "device/uefi"

var lastPutchar byte

func putchar(c byte) {
	prev := lastPutchar
	lastPutchar = c
	if c == '\n' && prev != '\r' {
		buf := [3]uefi.CHAR16{'\r', '\n', 0}
		uefi.ST().ConOut.OutputString(&buf[0])
		return
	}
	buf := [2]uefi.CHAR16{uefi.CHAR16(c), 0}
	uefi.ST().ConOut.OutputString(&buf[0])
}

func getchar() byte {
	return 0
}

func buffered() int {
	return 0
}

func initStdio() {
}
