//go:build baremetal && !(cortexm && qemu) && !attiny && !avrtiny && !gameboyadvance && !(tinygo.riscv && qemu) && !uefi

package runtime

// The targets excluded by the build tag define their own console functions.

import "machine"

func putchar(c byte) {
	// Drop early output so a print from a fault handler before InitSerial
	// does not cause a second fault.
	if machine.Serial == nil {
		return
	}
	machine.Serial.WriteByte(c)
}

func getchar() byte {
	for machine.Serial == nil || machine.Serial.Buffered() == 0 {
		Gosched()
	}
	v, _ := machine.Serial.ReadByte()
	return v
}

func buffered() int {
	if machine.Serial == nil {
		return 0
	}
	return machine.Serial.Buffered()
}

func initStdio() {
	machine.InitSerial()
}
