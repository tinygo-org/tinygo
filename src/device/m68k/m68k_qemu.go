//go:build m68k && qemu

package m68k

// QEMU user mode has no interrupts, and the status register is privileged.

func Status() uintptr {
	return 0
}

func DisableInterrupts() uintptr {
	return 0
}

func EnableInterrupts(status uintptr) {
}
