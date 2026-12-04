//go:build uefi

package runtime

import "device/uefi"

var (
	putcharCRLF = [3]uefi.CHAR16{'\r', '\n', 0}
	putcharBuf  = [2]uefi.CHAR16{0, 0}
)

func putchar(c byte) {
	if c == '\n' {
		uefi.ST().ConOut.OutputString(&putcharCRLF[0])
		return
	}
	putcharBuf[0] = uefi.CHAR16(c)
	uefi.ST().ConOut.OutputString(&putcharBuf[0])
}

func getchar() byte {
	return 0
}

func buffered() int {
	return 0
}

func initStdio() {
}
