//go:build tinygo.riscv && !tkey && platformhooks && platform.clic

package interrupt

func platformInterruptIn() bool

// In returns whether the CPU is currently executing inside an interrupt handler.
func In() bool {
	return platformInterruptIn()
}
